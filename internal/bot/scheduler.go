package bot

import (
	"context"
	"log/slog"
	"time"

	"github.com/robfig/cron/v3"
)

// tickEvery 是轮询间隔，三种提醒到期后都等下一次扫描入队。
const tickEvery = 30 * time.Second

type schedulerStore interface {
	DueTasks(ctx context.Context, now time.Time, limit int) ([]BotTask, error)
	AdvanceTaskAndCreateJob(ctx context.Context, task BotTask, next time.Time, enabled bool, maxPending int) (*BotJob, error)
}

// Scheduler 每隔半分钟扫一次 bot_tasks，到点的任务推进 next_run_at 后落库 bot_jobs 并唤醒节点。
//
// 为什么不用 cron 库自带的 in-memory scheduler：那玩意重启就丢，而且以后多副本会重复跑。
// next_run_at 落库 + CAS 推进，两种情况都安全。
type Scheduler struct {
	repo  schedulerStore
	waker botWaker
}

func NewScheduler(repo schedulerStore, waker botWaker) *Scheduler {
	return &Scheduler{repo: repo, waker: waker}
}

func (s *Scheduler) Run(ctx context.Context) {
	ticker := time.NewTicker(tickEvery)
	defer ticker.Stop()
	slog.Info("定时任务调度器启动", "interval", tickEvery)

	s.Tick(ctx)
	for {
		select {
		case <-ctx.Done():
			slog.Info("定时任务调度器停止", "err", ctx.Err())
			return
		case <-ticker.C:
			s.Tick(ctx)
		}
	}
}

// 从db中扫描定时任务，看看是否有需要执行的cron任务
func (s *Scheduler) Tick(ctx context.Context) {
	now := time.Now()
	tasks, err := s.repo.DueTasks(ctx, now, 20)
	if err != nil {
		slog.Error("扫描定时任务失败", "err", err)
		return
	}
	if len(tasks) > 0 {
		slog.Debug("扫描到到期任务", "count", len(tasks))
	}

	for _, task := range tasks {
		// 一次性提醒（cron 为空）：跑完就停用，不再推进
		next, enabled := task.NextRunAt, false

		// 如果不是一次性任务，则把enable设置为true
		if task.Cron != "" {
			spec, err := cron.ParseStandard(task.Cron)
			if err != nil {
				slog.Warn("定时任务 cron 不合法，跳过", "taskID", task.ID, "botID", task.BotID, "cron", task.Cron, "err", err)
				continue
			}
			next, enabled = spec.Next(now), true
		}

		job, err := s.repo.AdvanceTaskAndCreateJob(ctx, task, next, enabled, maxPendingJobsPerBot)
		if err != nil {
			slog.Error("定时任务入队失败，下次扫描重试", "taskID", task.ID, "botID", task.BotID, "err", err)
			continue
		}
		if job == nil {
			slog.Debug("定时任务已被其他调度器处理，跳过", "taskID", task.ID, "botID", task.BotID)
			continue
		}

		if err := s.waker.Wake(ctx, task.BotID); err != nil {
			slog.Warn("定时任务唤醒节点失败，等待兜底扫库恢复", "taskID", task.ID, "jobID", job.ID, "botID", task.BotID, "err", err)
		} else {
			slog.Info("定时任务已落库并唤醒节点", "taskID", task.ID, "jobID", job.ID, "botID", task.BotID, "userID", task.UserID, "nextRunAt", next, "enabled", enabled)
		}
	}
}
