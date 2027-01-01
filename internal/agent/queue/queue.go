// Package queue 给每个 bot 一条串行调度车道（lane）。
//
// 真实任务持久化在数据库 bot_jobs 表中，Queue 只接收轻量的"唤醒信号"：
// 同一 bot 收到多次唤醒会自动合并，lane 醒来后循环回调 drain 逐条从数据库抢占并执行，
// 保证同一 bot 在本进程内严格串行、跨 bot 受全局并发上限控制，并在空闲超时后触发休眠回调。
package queue

import (
	"context"
	"errors"
	"sync"
	"time"
)

// ErrBusy 队列已满。宁可拒绝一条新消息，也不无限堆积。
var ErrBusy = errors.New("上一个任务还没跑完，请稍后再发")

// laneIdle 一条 lane 空闲多久后退出。不退的话每个用过的 bot 都会留一条 goroutine。
const laneIdle = 10 * time.Minute

// Queue 是单进程按 bot 串行的唤醒执行器，并限制全局并发。
type Queue struct {
	drain  func(ctx context.Context, botID int64) bool
	sem    chan struct{} // 控制全局并发上限
	idle   time.Duration // 一条 lane 空闲多久后退出，测试里可以调小
	onIdle func(botID int64)

	mu      sync.Mutex
	lanes   map[int64]chan struct{}
	cancels map[int64]context.CancelFunc
}

// New 创建一个唤醒执行器。
// concurrency 是全局同时跑几个 bot 的上限；
// drain 每次尝试为 botID 抢占并执行一条任务，返回 true 表示本次确实执行了一条任务（应继续检查是否还有下一条）；
// idle <= 0 时使用默认空闲超时时间；onIdle 可为 nil。
func New(concurrency int, idle time.Duration, drain func(context.Context, int64) bool, onIdle func(botID int64)) *Queue {
	if idle <= 0 {
		idle = laneIdle
	}
	return &Queue{
		drain:   drain,
		sem:     make(chan struct{}, concurrency),
		idle:    idle,
		onIdle:  onIdle,
		lanes:   make(map[int64]chan struct{}),
		cancels: make(map[int64]context.CancelFunc),
	}
}

// Wake 非阻塞唤醒指定 bot 的串行车道；若已有未处理的唤醒信号则自动合并。
func (q *Queue) Wake(botID int64) {
	q.mu.Lock()
	ch, ok := q.lanes[botID]
	if !ok {
		ch = make(chan struct{}, 1)
		q.lanes[botID] = ch
		go q.lane(botID, ch)
	}
	// 锁内非阻塞投递，避免 lane 退出删 map 与投递之间产生丢信号竞态。
	select {
	case ch <- struct{}{}:
	default:
	}
	q.mu.Unlock()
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

// lane 是一个 bot 的串行 worker：被唤醒后持续调用 drain 排空任务，空闲超时后触发 onIdle 休眠并退出。
func (q *Queue) lane(botID int64, ch chan struct{}) {
	idle := time.NewTimer(q.idle)
	defer idle.Stop()

	ranAny := false
	for {
		select {
		case <-ch:
			if !idle.Stop() {
				select {
				case <-idle.C:
				default:
				}
			}

			for q.runOnce(botID) {
				ranAny = true
			}

			// 若本节点从未真正执行过该 bot 的任务（如归属已迁移、无效唤醒），直接退出避免空占 goroutine 与误触发休眠
			if !ranAny {
				q.mu.Lock()
				if len(ch) == 0 && q.lanes[botID] == ch {
					delete(q.lanes, botID)
					q.mu.Unlock()
					return
				}
				q.mu.Unlock()
			}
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
			if ranAny && q.onIdle != nil {
				q.onIdle(botID)
			}

			// 休眠期间若没有新唤醒到达，则安全摘除 lane 并退出；若有新唤醒则继续处理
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

// runOnce 占一个全局并发名额并尝试执行一条任务。
func (q *Queue) runOnce(botID int64) bool {
	q.sem <- struct{}{}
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

	return q.drain(ctx, botID)
}
