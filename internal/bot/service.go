package bot

import (
	"context"
	"log/slog"

	"gin-learn/internal/agent"
	"gin-learn/internal/agent/core"
	"gin-learn/internal/agent/queue"
)

type botStore interface {
	CreateBot(ctx context.Context, bot *Bot) error
	ListBots(ctx context.Context, userID int64) ([]*Bot, error)
	RemoveBot(ctx context.Context, botID, userID int64) error
	AppendHistory(ctx context.Context, chatHistory *ChatHistory) error
	DeleteHistory(ctx context.Context, id int64) error
	ListHistory(ctx context.Context, botID int64, limit int) ([]ChatHistory, error)
}

type jobPusher interface {
	Push(ctx context.Context, job queue.Job) error
}

type cancelPublisher interface {
	PublishCancel(ctx context.Context, botID int64) error
}

// BotService 负责在线请求路径：Bot CRUD、聊天历史查询、消息入队与停止广播。
type BotService struct {
	repo     botStore
	queue    jobPusher
	canceler cancelPublisher
}

func NewBotService(repo botStore, pusher jobPusher, canceler cancelPublisher) *BotService {
	return &BotService{
		repo:     repo,
		queue:    pusher,
		canceler: canceler,
	}
}

func (sv *BotService) CreateBot(ctx context.Context, userID int64, botName string) (*Bot, error) {
	bot := Bot{
		UserID:       userID,
		Name:         botName,
		SystemPrompt: agent.SystemPrompt,
	}
	err := sv.repo.CreateBot(ctx, &bot)
	if err != nil {
		slog.Error("创建 bot 失败", "userID", userID, "err", err)
	} else {
		slog.Info("创建 bot 成功", "userID", userID, "botID", bot.ID)
	}
	return &bot, err
}

func (sv *BotService) ListBots(ctx context.Context, userID int64) ([]*Bot, error) {
	return sv.repo.ListBots(ctx, userID)
}

func (sv *BotService) RemoveBot(ctx context.Context, userID, botID int64) error {
	err := sv.repo.RemoveBot(ctx, botID, userID)
	if err == nil {
		slog.Info("删除 bot 成功", "userID", userID, "botID", botID)
	}
	return err
}

// SendMessage 保存用户消息并投递到任务队列；入队失败时回滚刚写入的历史。
func (sv *BotService) SendMessage(ctx context.Context, userID, botID int64, prompt string) error {
	slog.Info("收到用户消息", "content", prompt, "botID", botID, "userID", userID)
	row := ChatHistory{BotID: botID, Role: RoleUser, Source: SourceUser, Content: prompt}
	if err := sv.repo.AppendHistory(ctx, &row); err != nil {
		slog.Error("保存用户消息失败", "botID", botID, "userID", userID, "err", err)
		return ErrAppendChatHistory
	}

	job := queue.Job{BotID: botID, UserID: userID, Source: SourceUser, Content: prompt}
	if err := sv.queue.Push(ctx, job); err != nil {
		slog.Error("用户消息入队失败", "botID", botID, "userID", userID, "historyID", row.ID, "err", err)
		if rollbackErr := sv.repo.DeleteHistory(ctx, row.ID); rollbackErr != nil {
			slog.Error("回滚用户消息失败", "botID", botID, "historyID", row.ID, "err", rollbackErr)
		}
		return err
	}
	slog.Info("用户消息已入队", "botID", botID, "userID", userID, "historyID", row.ID)
	return nil
}

// Stop 通过集群广播停止指令，使实际运行该 bot 的节点中断当前任务。
func (sv *BotService) Stop(ctx context.Context, userID, botID int64) error {
	slog.Info("收到停止 bot 请求", "userID", userID, "botID", botID)
	return sv.canceler.PublishCancel(ctx, botID)
}

// History 返回给前端还原聊天记录的事件列表（payload 已截断，与实时 SSE 事件结构一致）。
func (sv *BotService) History(ctx context.Context, userID, botID int64, limit int) ([]core.ChatEventVO, error) {
	rows, err := sv.repo.ListHistory(ctx, botID, limit)
	if err != nil {
		slog.Error("加载对话历史失败", "userID", userID, "botID", botID, "limit", limit, "err", err)
		return nil, err
	}
	for len(rows) > 0 && rows[0].Role == RoleTool {
		rows = rows[1:]
	}

	vos := make([]core.ChatEventVO, 0, len(rows))
	for _, row := range rows {
		vo, err := rowToVO(row)
		if err != nil {
			slog.Error("转换对话历史失败", "botID", botID, "historyID", row.ID, "err", err)
			return nil, err
		}
		if vo != nil {
			vo.BotID = botID
			vo.Source = row.Source
			vo.At = row.CreatedAt
			vos = append(vos, *vo)
		}
	}
	return vos, nil
}
