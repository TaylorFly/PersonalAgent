package bot

import (
	"context"
	"errors"
	"log/slog"
	"time"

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

// SaveSummary 记下新摘要和水位线。没有行就插，有就覆盖。
func (repo *BotRepository) SaveSummary(ctx context.Context, botID int64, summary string, firstKeptID int64, tokensBefore int) error {
	row := map[string]any{
		"bot_id":        botID,
		"summary":       summary,
		"first_kept_id": firstKeptID,
		"tokens_before": tokensBefore,
	}
	return repo.db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "bot_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"summary", "first_kept_id", "tokens_before"}),
		}).
		Table("bot_context").
		Create(row).Error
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

// AdvanceTask 用 next_run_at 做乐观锁：只有"我看到的那次"还没被别人推进时才成功。
// 一次性提醒（cron 为空）跑完把 enabled 置 0，永久任务则推进到下一次。
// 返回值 ok=false 表示这一拍交给别人跑，本次跳过。
func (repo *BotRepository) AdvanceTask(ctx context.Context, taskID int64, expect, next time.Time, enabled bool) (bool, error) {
	res := repo.db.WithContext(ctx).Model(&BotTask{}).
		Where("id = ? and next_run_at = ?", taskID, expect).
		Updates(map[string]any{"next_run_at": next, "enabled": enabled})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}
