package bot

import "context"

type BotService struct {
	repo *BotRepository
}

func NewBotService(repo *BotRepository) *BotService {
	return &BotService{repo: repo}
}

func (sv *BotService) CreateBot(ctx context.Context, userID int64, botName string) (*Bot, error) {
	var bot Bot
	bot.UserID = userID
	bot.Name = botName
	err := sv.repo.CreateBot(ctx, &bot)
	return &bot, err
}

func (sv *BotService) ListBots(ctx context.Context, userID int64) ([]*Bot, error) {
	return sv.repo.ListBots(ctx, userID)
}

func (sv *BotService) RemoveBot(ctx context.Context, botID int64) error {
	return sv.repo.RemoveBot(ctx, botID)
}
