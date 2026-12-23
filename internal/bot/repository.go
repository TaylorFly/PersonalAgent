package bot

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"gin-learn/internal/agent"
	"gin-learn/internal/agent/queue"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type BotRepository struct {
	db *gorm.DB
}

func NewBotRepository(db *gorm.DB) *BotRepository {
	return &BotRepository{db: db}
}

func (repo *BotRepository) CreateBot(ctx context.Context, bot *Bot) error {
	return repo.db.WithContext(ctx).Create(bot).Error
}

// GetBot 取一条 bot（内部使用，不校验归属）。
// 只给任务执行、定时提醒这类已经过入口校验的路径用；面向用户的接口一律用 GetOwnedBot。
func (repo *BotRepository) GetBot(ctx context.Context, botID int64) (*Bot, error) {
	var b Bot
	err := repo.db.WithContext(ctx).First(&b, botID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrBotNotFound
	}
	return &b, err
}

// 判断bot是否属于该用户
func (repo *BotRepository) IsOwnedBot(ctx context.Context, botID, userID int64) bool {
	var b Bot
	err := repo.db.WithContext(ctx).First(&b, botID).Error
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Error("查询 bot 归属失败", "botID", botID, "userID", userID, "err", err)
		}
		return false
	}
	return b.UserID == userID
}

func (repo *BotRepository) ListBots(ctx context.Context, userID int64) ([]*Bot, error) {
	var bots []*Bot
	err := repo.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("id desc").
		Find(&bots).Error
	if err != nil {
		slog.Error("查询 bot 列表失败", "userID", userID, "err", err)
		return []*Bot{}, ErrBotNotFound
	}
	return bots, nil
}

// RemoveBot 只删除属于 userID 的 bot；不属于时按不存在处理。
func (repo *BotRepository) RemoveBot(ctx context.Context, botID, userID int64) error {
	res := repo.db.WithContext(ctx).
		Where("id = ? AND user_id = ?", botID, userID).
		Delete(&Bot{})
	if res.Error != nil {
		slog.Error("删除 bot 失败", "botID", botID, "userID", userID, "err", res.Error)
		return ErrRemoveFailed
	}
	if res.RowsAffected == 0 {
		return ErrBotNotFound
	}
	return nil
}

func (repo *BotRepository) AppendHistory(ctx context.Context, chatHistory *ChatHistory) error {
	return repo.db.WithContext(ctx).Create(chatHistory).Error
}

// AppendHistoryForJob 携带 Fencing Token（jobID + nodeID + epoch）写入对话历史：
// 在同一事务内锁定对应 bot_jobs 行并校验租约归属，防止假死旧节点苏醒后写穿 chat_history。
// 若任务已非当前节点当前纪元持有，返回 (false, ErrJobLeaseLost)；
// 若写入的是 RoleUser（如定时任务首条消息），则关联 job_epoch=0 且按 job_id 幂等去重，已存在时返回 (false, nil)。
func (repo *BotRepository) AppendHistoryForJob(ctx context.Context, jobID int64, nodeID string, epoch int64, chatHistory *ChatHistory) (bool, error) {
	inserted := false
	err := repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var active BotJob
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id").
			Where("id = ? AND status = ? AND owner_node = ? AND epoch = ?", jobID, JobStatusRunning, nodeID, epoch).
			First(&active).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrJobLeaseLost
		}
		if err != nil {
			return err
		}

		chatHistory.JobID = jobID
		if chatHistory.Role == RoleUser {
			chatHistory.JobEpoch = 0
			var existing int64
			if err := tx.Model(&ChatHistory{}).
				Where("job_id = ? AND role = ?", jobID, RoleUser).
				Count(&existing).Error; err != nil {
				return err
			}
			if existing > 0 {
				return nil
			}
		} else {
			chatHistory.JobEpoch = epoch
		}

		if err := tx.Create(chatHistory).Error; err != nil {
			return err
		}
		inserted = true
		return nil
	})
	return inserted, err
}

// DeleteHistory 回滚一条刚写入的历史（入队失败时用）。
func (repo *BotRepository) DeleteHistory(ctx context.Context, id int64) error {
	return repo.db.WithContext(ctx).Delete(&ChatHistory{}, id).Error
}

// GetContext 取上下文状态，没有就是零值（还没压过缩）。
func (repo *BotRepository) GetContext(ctx context.Context, botID int64) (*BotContext, error) {
	var state BotContext
	err := repo.db.WithContext(ctx).Where("bot_id = ?", botID).Take(&state).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &BotContext{BotID: botID}, nil
	}
	return &state, err
}

// SaveSummaryForJob 携带 Fencing Token 记下新摘要和水位线，防止假死旧节点覆盖 bot_context。
func (repo *BotRepository) SaveSummaryForJob(ctx context.Context, jobID int64, nodeID string, epoch int64, botID int64, summary string, firstKeptID int64, tokensBefore int) error {
	return repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var active BotJob
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id").
			Where("id = ? AND status = ? AND owner_node = ? AND epoch = ?", jobID, JobStatusRunning, nodeID, epoch).
			First(&active).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrJobLeaseLost
		}
		if err != nil {
			return err
		}

		row := map[string]any{
			"bot_id":        botID,
			"summary":       summary,
			"first_kept_id": firstKeptID,
			"tokens_before": tokensBefore,
		}
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "bot_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"summary", "first_kept_id", "tokens_before"}),
		}).
			Table("bot_context").
			Create(row).Error
	})
}

// ListHistorySince 取 id > afterID 的聊天记录（正序）。0 表示全部。
func (repo *BotRepository) ListHistorySince(ctx context.Context, botID, afterID int64) ([]ChatHistory, error) {
	var rows []ChatHistory
	err := repo.db.WithContext(ctx).
		Where("bot_id = ? and id > ?", botID, afterID).
		Order("id asc").
		Find(&rows).Error
	return rows, err
}

// ListHistoryFrom 取 id >= fromID 的聊天记录（正序），供上下文压缩水位线 first_kept_id 使用。0 表示全部。
func (repo *BotRepository) ListHistoryFrom(ctx context.Context, botID, fromID int64) ([]ChatHistory, error) {
	var rows []ChatHistory
	err := repo.db.WithContext(ctx).
		Where("bot_id = ? and id >= ?", botID, fromID).
		Order("id asc").
		Find(&rows).Error
	return rows, err
}

// ListHistory 取某个 bot 的聊天记录，按时间正序返回（老 -> 新）。
// limit > 0 时只取最近 limit 条；limit <= 0（如 -1）表示全部。
func (repo *BotRepository) ListHistory(ctx context.Context, botID int64, limit int) ([]ChatHistory, error) {
	var rows []ChatHistory
	q := repo.db.WithContext(ctx).Where("bot_id = ?", botID)

	if limit > 0 {
		// 倒序取最近 N 条（走 idx_chat_history_bot），再翻回正序，比 offset 分页便宜
		if err := q.Order("id desc").Limit(limit).Find(&rows).Error; err != nil {
			return nil, err
		}
		for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
			rows[i], rows[j] = rows[j], rows[i]
		}
		return rows, nil
	}

	return rows, q.Order("id asc").Find(&rows).Error
}

func (repo *BotRepository) CreateTask(ctx context.Context, task *BotTask) error {
	return repo.db.WithContext(ctx).Create(task).Error
}

// due：到期的
// DueTasks 取出到点该跑的定时任务。调度器拿到后先推进 next_run_at 再入队。
func (repo *BotRepository) DueTasks(ctx context.Context, now time.Time, limit int) ([]BotTask, error) {
	var tasks []BotTask
	err := repo.db.WithContext(ctx).
		Where("enabled = 1 and next_run_at <= ?", now).
		Order("next_run_at").
		Limit(limit).
		Find(&tasks).Error
	return tasks, err
}

// AdvanceTaskAndCreateJob 在同一事务中推进定时任务并入队。CAS 未命中时返回 nil, nil。
func (repo *BotRepository) AdvanceTaskAndCreateJob(ctx context.Context, task BotTask, next time.Time, enabled bool, maxPending int) (*BotJob, error) {
	var job *BotJob
	err := repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&BotTask{}).
			Where("id = ? and next_run_at = ?", task.ID, task.NextRunAt).
			Updates(map[string]any{"next_run_at": next, "enabled": enabled})
		if res.Error != nil || res.RowsAffected == 0 {
			return res.Error
		}

		job = &BotJob{BotID: task.BotID, UserID: task.UserID, Source: SourceCron, Content: task.Prompt}
		return createJob(tx, job, maxPending)
	})
	if err != nil {
		return nil, err
	}
	return job, nil
}

// CreateUserMessageAndJob 在同一事务内写入用户聊天记录与待执行任务。
// 若该 bot 的待执行任务数已达到 maxPending 上限，返回 queue.ErrBusy。
func (repo *BotRepository) CreateUserMessageAndJob(ctx context.Context, history *ChatHistory, job *BotJob, maxPending int) error {
	return repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := createJob(tx, job, maxPending); err != nil {
			return err
		}
		history.JobID = job.ID
		history.JobEpoch = 0
		return tx.Create(history).Error
	})
}

func createJob(tx *gorm.DB, job *BotJob, maxPending int) error {
	if maxPending > 0 {
		var pending int64
		if err := tx.Model(&BotJob{}).
			Where("bot_id = ? AND status = ?", job.BotID, JobStatusPending).
			Count(&pending).Error; err != nil {
			return err
		}
		if pending >= int64(maxPending) {
			return queue.ErrBusy
		}
	}
	if job.Status == "" {
		job.Status = JobStatusPending
	}
	return tx.Create(job).Error
}

// ClaimNextJob 在单 bot 行级互斥锁保护下抢占下一条可执行任务：
//   - 若该 bot 已有未过期的 running 任务，返回 nil（保证跨节点同 bot 严格串行）；
//   - 若存在租约已过期的 running 任务（原节点宕机或假死），若未超过 maxAttempts 则递增 epoch 接管，否则标为 failed；
//   - 否则按 id 正序取出最早一条 pending 任务并置为 running。
func (repo *BotRepository) ClaimNextJob(ctx context.Context, botID int64, nodeID string, leaseTTL time.Duration, maxAttempts int) (*BotJob, error) {
	var claimed *BotJob
	now := time.Now()
	leaseUntil := now.Add(leaseTTL)

	err := repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 锁住 bots 对应行，保证多节点并发抢占同一 bot 的任务时严格串行
		var b Bot
		// SELECT id FROM bots WHERE id = % LIMIT 1 FOR UPDATE;
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id").
			Where("id = ?", botID).
			First(&b).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}

		// 1. 先检查是否有遗留或正在跑的 running 任务
		var running BotJob
		err = tx.Where("bot_id = ? AND status = ?", botID, JobStatusRunning).
			Order("id asc").
			First(&running).Error
		switch {
		case err == nil:
			if running.LeaseUntil != nil && running.LeaseUntil.After(now) {
				// 已有节点持有有效租约正在执行，不并发启动第二条
				return nil
			}
			// 租约已过期：超限则标失败并清理半成品历史，否则递增 epoch 接管并清理旧纪元半成品历史
			if maxAttempts > 0 && running.Epoch >= int64(maxAttempts) {
				if err := tx.Model(&BotJob{}).
					Where("id = ? AND status = ? AND epoch = ?", running.ID, JobStatusRunning, running.Epoch).
					Updates(map[string]any{"status": JobStatusFailed, "lease_until": nil}).Error; err != nil {
					return err
				}
				if err := tx.Where("job_id = ? AND job_epoch > 0", running.ID).Delete(&ChatHistory{}).Error; err != nil {
					return err
				}
				slog.Error("过期任务达到最大尝试次数，标记失败并清理半成品历史", "jobID", running.ID, "botID", botID, "epoch", running.Epoch)
			} else {
				nextEpoch := running.Epoch + 1
				if err := tx.Model(&BotJob{}).
					Where("id = ? AND status = ? AND epoch = ?", running.ID, JobStatusRunning, running.Epoch).
					Updates(map[string]any{
						"owner_node":  nodeID,
						"epoch":       nextEpoch,
						"lease_until": leaseUntil,
					}).Error; err != nil {
					return err
				}
				// 当前成功抢占一条未完成的job，则将之前的Agent产生的对话历史删除
				if err := tx.Where("job_id = ? AND job_epoch > 0 AND job_epoch < ?", running.ID, nextEpoch).Delete(&ChatHistory{}).Error; err != nil {
					return err
				}
				running.OwnerNode = nodeID
				running.Epoch = nextEpoch
				running.LeaseUntil = &leaseUntil
				claimed = &running
				return nil
			}
		case !errors.Is(err, gorm.ErrRecordNotFound):
			return err
		}

		// 2. 没有进行中的任务，按 FIFO 取最早一条 pending 任务
		var pending BotJob
		err = tx.Where("bot_id = ? AND status = ?", botID, JobStatusPending).
			Order("id asc").
			First(&pending).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}

		nextEpoch := pending.Epoch + 1
		if err := tx.Model(&BotJob{}).
			Where("id = ? AND status = ?", pending.ID, JobStatusPending).
			Updates(map[string]any{
				"status":      JobStatusRunning,
				"owner_node":  nodeID,
				"epoch":       nextEpoch,
				"lease_until": leaseUntil,
			}).Error; err != nil {
			return err
		}
		pending.Status = JobStatusRunning
		pending.OwnerNode = nodeID
		pending.Epoch = nextEpoch
		pending.LeaseUntil = &leaseUntil
		claimed = &pending
		return nil
	})
	return claimed, err
}

// RenewJobLease 仅在任务仍由本节点且同 epoch 持有时续约（Fencing Token 校验）。
func (repo *BotRepository) RenewJobLease(ctx context.Context, jobID int64, nodeID string, epoch int64, leaseUntil time.Time) (bool, error) {
	res := repo.db.WithContext(ctx).Model(&BotJob{}).
		Where("id = ? AND status = ? AND owner_node = ? AND epoch = ?", jobID, JobStatusRunning, nodeID, epoch).
		Update("lease_until", leaseUntil)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// FinishJob 仅在任务仍由本节点且同 epoch 持有时写入终态，防止假死旧节点覆盖新节点状态。
func (repo *BotRepository) FinishJob(ctx context.Context, jobID int64, nodeID string, epoch int64, status string) (bool, error) {
	res := repo.db.WithContext(ctx).Model(&BotJob{}).
		Where("id = ? AND status = ? AND owner_node = ? AND epoch = ?", jobID, JobStatusRunning, nodeID, epoch).
		Updates(map[string]any{"status": status, "lease_until": nil})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// ListActionableBotIDs 扫描存在超时未续约 running 任务，或无 running 任务却滞留的 pending 任务的 bot_id，供兜底恢复唤醒。
func (repo *BotRepository) ListActionableBotIDs(ctx context.Context, now, stalePendingBefore time.Time, limit int) ([]int64, error) {
	var botIDs []int64
	err := repo.db.WithContext(ctx).Model(&BotJob{}).
		Distinct("bot_id").
		Where("(status = ? AND (lease_until IS NULL OR lease_until <= ?)) OR (status = ? AND updated_at <= ? AND NOT EXISTS (SELECT 1 FROM bot_jobs r WHERE r.bot_id = bot_jobs.bot_id AND r.status = ?))",
			JobStatusRunning, now, JobStatusPending, stalePendingBefore, JobStatusRunning).
		Limit(limit).
		Pluck("bot_id", &botIDs).Error
	return botIDs, err
}

// UpsertUserSoul 在 user_memories 中写入或更新用户的唯一 soul 记录。
func (repo *BotRepository) UpsertUserSoul(ctx context.Context, userID int64, content string) error {
	return repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []UserMemory
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ? AND kind = ?", userID, agent.MemoryKindSoul).
			Order("id asc").
			Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return tx.Create(&UserMemory{
				UserID:  userID,
				Kind:    agent.MemoryKindSoul,
				Content: content,
			}).Error
		}
		if rows[0].Content != content {
			if err := tx.Model(&UserMemory{}).
				Where("id = ?", rows[0].ID).
				Update("content", content).Error; err != nil {
				return err
			}
		}
		if len(rows) > 1 {
			extraIDs := make([]int64, 0, len(rows)-1)
			for _, r := range rows[1:] {
				extraIDs = append(extraIDs, r.ID)
			}
			return tx.Where("id IN ?", extraIDs).Delete(&UserMemory{}).Error
		}
		return nil
	})
}

// ListUserMemories 按 id 正序返回用户的所有长期记忆记录（含 soul、user、memory 三类）。
func (repo *BotRepository) ListUserMemories(ctx context.Context, userID int64) ([]UserMemory, error) {
	var rows []UserMemory
	err := repo.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("id asc").
		Find(&rows).Error
	return rows, err
}

// CreateUserMemory 新增一条用户级长期记忆。
func (repo *BotRepository) CreateUserMemory(ctx context.Context, mem *UserMemory) error {
	return repo.db.WithContext(ctx).Create(mem).Error
}

// UpdateUserMemory 更新归属于 userID 的指定条目（仅限 user / memory）；不存在或不属于该用户返回 (false, nil)。
func (repo *BotRepository) UpdateUserMemory(ctx context.Context, userID, id int64, content string) (bool, error) {
	var existing UserMemory
	err := repo.db.WithContext(ctx).
		Where("id = ? AND user_id = ? AND kind IN ?", id, userID, []string{agent.MemoryKindUser, agent.MemoryKindMemory}).
		Take(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if existing.Content == content {
		return true, nil
	}
	res := repo.db.WithContext(ctx).
		Model(&UserMemory{}).
		Where("id = ? AND user_id = ? AND kind IN ?", id, userID, []string{agent.MemoryKindUser, agent.MemoryKindMemory}).
		Update("content", content)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

// DeleteUserMemory 删除归属于 userID 的指定条目（仅限 user / memory）；不存在或不属于该用户返回 (false, nil)。
func (repo *BotRepository) DeleteUserMemory(ctx context.Context, userID, id int64) (bool, error) {
	res := repo.db.WithContext(ctx).
		Where("id = ? AND user_id = ? AND kind IN ?", id, userID, []string{agent.MemoryKindUser, agent.MemoryKindMemory}).
		Delete(&UserMemory{})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}
