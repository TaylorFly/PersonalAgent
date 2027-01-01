package reminder

import (
	"context"
	"log/slog"
	"time"

	"github.com/robfig/cron/v3"
)

const (
	tickEvery            = 30 * time.Second
	maxPendingJobsPerBot = 8
)

type Waker interface {
	Wake(ctx context.Context, botID int64) error
}

// Scheduler 每隔半分钟扫一次 bot_tasks，到点的任务推进 next_run_at 后落库 bot_jobs 并唤醒节点。
type Scheduler struct {
	repo  SchedulerStore
	waker Waker
}

func NewScheduler(repo SchedulerStore, waker Waker) *Scheduler {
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

func (s *Scheduler) Tick(ctx context.Context) {
	now := time.Now()
	tasks, err := s.repo.Due(ctx, now, 20)
	if err != nil {
		slog.Error("扫描定时任务失败", "err", err)
		return
	}
	if len(tasks) > 0 {
		slog.Debug("扫描到到期任务", "count", len(tasks))
	}

	for _, task := range tasks {
		next, enabled := task.NextRunAt, false
		if task.Cron != "" {
			spec, err := cron.ParseStandard(task.Cron)
			if err != nil {
				slog.Warn("定时任务 cron 不合法，跳过", "taskID", task.ID, "botID", task.BotID, "cron", task.Cron, "err", err)
				continue
			}
			next, enabled = spec.Next(now), true
		}

		jobID, err := s.repo.AdvanceAndCreateJob(ctx, task, next, enabled, maxPendingJobsPerBot)
		if err != nil {
			slog.Error("定时任务入队失败，下次扫描重试", "taskID", task.ID, "botID", task.BotID, "err", err)
			continue
		}
		if jobID == 0 {
			slog.Debug("定时任务已被其他调度器处理，跳过", "taskID", task.ID, "botID", task.BotID)
			continue
		}

		if err := s.waker.Wake(ctx, task.BotID); err != nil {
			slog.Warn("定时任务唤醒节点失败，等待兜底扫库恢复", "taskID", task.ID, "jobID", jobID, "botID", task.BotID, "err", err)
		} else {
			slog.Info("定时任务已落库并唤醒节点", "taskID", task.ID, "jobID", jobID, "botID", task.BotID, "userID", task.UserID, "nextRunAt", next, "enabled", enabled)
		}
	}
}
