package bot

import (
	"context"
	"errors"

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
