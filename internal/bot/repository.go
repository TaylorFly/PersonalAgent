package bot

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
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

// GetBot 取一条 bot。StartAgent 需要它的 system_prompt 和 model。
func (repo *BotRepository) GetBot(ctx context.Context, botID int64) (*Bot, error) {
	var b Bot
	err := repo.db.WithContext(ctx).First(&b, botID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrBotNotFound
	}
	return &b, err
}

func (repo *BotRepository) ListBots(ctx context.Context, userID int64) ([]*Bot, error) {
	var bots []*Bot
	err := repo.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("id desc").
		Find(&bots).Error
	if err != nil {
		return []*Bot{}, ErrBotNotFound
	}
	return bots, nil
}

func (repo *BotRepository) RemoveBot(ctx context.Context, botID int64) error {
	res := repo.db.WithContext(ctx).Delete(&Bot{}, botID)
	if res.Error != nil {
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
