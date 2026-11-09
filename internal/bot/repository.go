package bot

import (
	"context"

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
