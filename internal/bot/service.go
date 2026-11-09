package bot

import (
	"context"
	"errors"
	"gin-learn/internal/agent"
	"gin-learn/internal/agent/sandbox"
	"gin-learn/internal/agent/tools"
	"strconv"

	"github.com/openai/openai-go/v3"
)

type BotService struct {
	repo  *BotRepository
	agent *agent.Agent
}

func NewBotService(repo *BotRepository, agent *agent.Agent) *BotService {
	return &BotService{repo: repo, agent: agent}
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

func (sv *BotService) StartAgent(botID int64, userPrompt string) error {
	context := context.Background()
	box, err := sandbox.Start(context, strconv.FormatUint(uint64(botID), 10))
	if err != nil {
		return errors.New("启动沙箱失败")
	}

	reg := tools.NewSandboxRegistry(box)
	go func() {
		defer box.Close()
		sv.agent.Run(context, reg, botID, []agent.Prompt{openai.UserMessage(userPrompt)})
	}()
	return nil
}
