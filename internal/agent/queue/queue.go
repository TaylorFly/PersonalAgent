// Package queue 给每个 bot 一条串行队列。
//
// 用户消息和定时任务排同一条队，保证同一个 bot 任何时刻只有一个 agent 在跑：
// 两个 run 交错写历史、互相覆盖记忆文件，是最难查的一类 bug。
// Queue 是单进程执行器：用内存 lane 保证同 Bot 串行，并限制全局并发。
// 任务的持久化投递由 RabbitMQ 负责，多个进程同时消费时不能直接沿用这套串行保证。
package queue

import (
	"context"
	"errors"
	"sync"
	"time"
)

// ErrBusy 队列已满。宁可拒绝一条新消息，也不无限堆积。
var ErrBusy = errors.New("上一个任务还没跑完，请稍后再发")

// 单条 lane 的待跑上限（不含正在跑的那条）
const laneDepth = 8

type Job struct {
	BotID   int64
	UserID  int64
	Source  string // user | cron
	Content string

	done func() // 消息执行的收尾动作，例如 RabbitMQ ACK
}

type Queue struct {
	run    func(context.Context, Job)
	sem    chan struct{} // 控制全局并发上限，作用就类似信号量，用struct{}就是因为它不占额外的内存
	idle   time.Duration // 一条 lane 空闲多久后退出，测试里可以调小
	onIdle func(botID int64)

	mu      sync.Mutex
	lanes   map[int64]chan Job
	cancels map[int64]context.CancelFunc
}

// New 创建一个队列。concurrency 是全局同时跑几个 bot 的上限；
// idle <= 0 时使用默认空闲超时时间；onIdle 可为 nil。
func New(concurrency int, idle time.Duration, run func(context.Context, Job), onIdle func(botID int64)) *Queue {
	if idle <= 0 {
		idle = laneIdle
	}
	return &Queue{
		run:     run, // 真正执行job的方法
		sem:     make(chan struct{}, concurrency),
		idle:    idle,
		onIdle:  onIdle,
		lanes:   make(map[int64]chan Job), // 英文为“车道”，每个Bot是串行的，很像车流，取出一个跑完，再跑下一个
		cancels: make(map[int64]context.CancelFunc),
	}
}

// Push 不阻塞：入队成功立刻返回，队列满了返回 ErrBusy。
func (q *Queue) Push(job Job) error {
	q.mu.Lock()
	defer q.mu.Unlock()

	ch, ok := q.lanes[job.BotID]
	if !ok {
		ch = make(chan Job, laneDepth)
		q.lanes[job.BotID] = ch
		// 如果是第一次创建这个lane,则在后台一直取这个lane中的job执行
		go q.lane(job.BotID, ch)
	}

	select {
	case ch <- job:
		return nil
	default:
		return ErrBusy
	}
}

// Cancel 掐断某个 bot 正在跑的那条（用户点"停止"），排队中的不动。
func (q *Queue) Cancel(botID int64) {
	q.mu.Lock()
	cancel := q.cancels[botID]
	q.mu.Unlock()

	if cancel != nil {
		cancel()
	}
}

// laneIdle 一条 lane 空闲多久后退出。不退的话每个用过的 bot 都会留一条
// 永远阻塞在 range 上的 goroutine（range 只在通道 close 后才结束，而我们从没关过它）。
const laneIdle = 10 * time.Minute

// lane 是一个 bot 的串行 worker：取出一个、跑完、再取下一个。
func (q *Queue) lane(botID int64, ch chan Job) {
	idle := time.NewTimer(q.idle)
	defer idle.Stop()

	for {
		select {
		case job := <-ch:
			if !idle.Stop() {
				select {
				case <-idle.C:
				default:
				}
			}
			q.handle(botID, job)
			idle.Reset(q.idle)

		case <-idle.C:
			q.mu.Lock()
			if len(ch) > 0 || q.lanes[botID] != ch {
				q.mu.Unlock()
				idle.Reset(q.idle)
				continue
			}
			q.mu.Unlock()

			// 在摘除 lane 之前于本 goroutine 内执行休眠回调，保证同 bot 的休眠与下次执行严格串行
			if q.onIdle != nil {
				q.onIdle(botID)
			}

			// 休眠期间若没有新消息塞入，则安全摘除 lane 并退出；若有新消息到达则继续处理
			q.mu.Lock()
			if len(ch) == 0 && q.lanes[botID] == ch {
				delete(q.lanes, botID)
				q.mu.Unlock()
				return
			}
			q.mu.Unlock()
			idle.Reset(q.idle)
		}
	}
}

// handle 执行一个 job：占全局并发名额、登记取消函数（供 Stop 用），跑完再还回去。
func (q *Queue) handle(botID int64, job Job) {
	q.sem <- struct{}{} // 全局并发上限，跨 bot 生效
	defer func() { <-q.sem }()

	ctx, cancel := context.WithCancel(context.Background())
	q.mu.Lock()
	q.cancels[botID] = cancel
	q.mu.Unlock()

	defer func() {
		cancel()
		q.mu.Lock()
		delete(q.cancels, botID)
		q.mu.Unlock()
	}()

	q.run(ctx, job)
}
