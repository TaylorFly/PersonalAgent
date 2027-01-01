package reminder

import (
	"context"
	"errors"
	"time"

	"swift/internal/agent/queue"

	"gorm.io/gorm"
)

type Store interface {
	GetBotUserID(ctx context.Context, botID int64) (int64, error)
	IsOwnedBot(ctx context.Context, botID, userID int64) bool
	Create(ctx context.Context, task *Task) error
	List(ctx context.Context, userID, botID int64) ([]Task, error)
	Get(ctx context.Context, userID, taskID int64) (*Task, error)
	Update(ctx context.Context, task *Task) (bool, error)
	Delete(ctx context.Context, userID, taskID int64) (bool, error)
}

type SchedulerStore interface {
	Due(ctx context.Context, now time.Time, limit int) ([]Task, error)
	AdvanceAndCreateJob(ctx context.Context, task Task, next time.Time, enabled bool, maxPending int) (int64, error)
}

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) GetBotUserID(ctx context.Context, botID int64) (int64, error) {
	var row struct{ UserID int64 }
	err := r.db.WithContext(ctx).Table("bots").Select("user_id").Where("id = ?", botID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, ErrBotNotFound
	}
	return row.UserID, err
}

func (r *Repository) IsOwnedBot(ctx context.Context, botID, userID int64) bool {
	uid, err := r.GetBotUserID(ctx, botID)
	return err == nil && uid == userID
}

func (r *Repository) Create(ctx context.Context, task *Task) error {
	return r.db.WithContext(ctx).Create(task).Error
}

func (r *Repository) List(ctx context.Context, userID, botID int64) ([]Task, error) {
	var tasks []Task
	q := r.db.WithContext(ctx).Where("user_id = ?", userID)
	if botID > 0 {
		q = q.Where("bot_id = ?", botID)
	}
	err := q.Order("enabled desc, next_run_at asc, id desc").Find(&tasks).Error
	return tasks, err
}

func (r *Repository) Get(ctx context.Context, userID, taskID int64) (*Task, error) {
	var task Task
	err := r.db.WithContext(ctx).
		Where("id = ? AND user_id = ?", taskID, userID).
		Take(&task).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	return &task, err
}

func (r *Repository) Update(ctx context.Context, task *Task) (bool, error) {
	var existing Task
	err := r.db.WithContext(ctx).
		Select("id").
		Where("id = ? AND user_id = ?", task.ID, task.UserID).
		Take(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	res := r.db.WithContext(ctx).
		Model(&Task{}).
		Where("id = ? AND user_id = ?", task.ID, task.UserID).
		Updates(map[string]any{
			"cron":        task.Cron,
			"prompt":      task.Prompt,
			"enabled":     task.Enabled,
			"next_run_at": task.NextRunAt,
		})
	if res.Error != nil {
		return false, res.Error
	}
	return true, nil
}

func (r *Repository) Delete(ctx context.Context, userID, taskID int64) (bool, error) {
	res := r.db.WithContext(ctx).
		Where("id = ? AND user_id = ?", taskID, userID).
		Delete(&Task{})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

// Due 取出到点该跑的定时任务。调度器拿到后先推进 next_run_at 再入队。
func (r *Repository) Due(ctx context.Context, now time.Time, limit int) ([]Task, error) {
	var tasks []Task
	err := r.db.WithContext(ctx).
		Where("enabled = 1 and next_run_at <= ?", now).
		Order("next_run_at").
		Limit(limit).
		Find(&tasks).Error
	return tasks, err
}

type cronJob struct {
	ID      int64  `gorm:"primaryKey"`
	BotID   int64
	UserID  int64
	Source  string `gorm:"size:16;default:cron"`
	Content string `gorm:"type:mediumtext"`
	Status  string `gorm:"size:16;default:pending"`
}

func (cronJob) TableName() string { return "bot_jobs" }

// AdvanceAndCreateJob 在同一事务中推进定时任务并写入 bot_jobs。CAS 未命中时返回 0, nil。
func (r *Repository) AdvanceAndCreateJob(ctx context.Context, task Task, next time.Time, enabled bool, maxPending int) (int64, error) {
	var jobID int64
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&Task{}).
			Where("id = ? and next_run_at = ?", task.ID, task.NextRunAt).
			Updates(map[string]any{"next_run_at": next, "enabled": enabled})
		if res.Error != nil || res.RowsAffected == 0 {
			return res.Error
		}
		if maxPending > 0 {
			var pending int64
			if err := tx.Model(&cronJob{}).
				Where("bot_id = ? AND status = ?", task.BotID, "pending").
				Count(&pending).Error; err != nil {
				return err
			}
			if pending >= int64(maxPending) {
				return queue.ErrBusy
			}
		}
		job := cronJob{BotID: task.BotID, UserID: task.UserID, Source: "cron", Content: task.Prompt, Status: "pending"}
		if err := tx.Create(&job).Error; err != nil {
			return err
		}
		jobID = job.ID
		return nil
	})
	return jobID, err
}
