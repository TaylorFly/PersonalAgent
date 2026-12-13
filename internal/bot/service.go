package bot

import (
	"context"
	"errors"
	"log/slog"

	"gin-learn/internal/agent"
	"gin-learn/internal/agent/core"
	"gin-learn/internal/agent/queue"
)

const maxPendingJobsPerBot = 8

type botStore interface {
	CreateBot(ctx context.Context, bot *Bot) error
	ListBots(ctx context.Context, userID int64) ([]*Bot, error)
	RemoveBot(ctx context.Context, botID, userID int64) error
	CreateUserMessageAndJob(ctx context.Context, history *ChatHistory, job *BotJob, maxPending int) error
	ListHistory(ctx context.Context, botID int64, limit int) ([]ChatHistory, error)
	ListHistorySince(ctx context.Context, botID, afterID int64) ([]ChatHistory, error)
}

type botWaker interface {
	Wake(ctx context.Context, botID int64) error
}

type cancelPublisher interface {
	PublishCancel(ctx context.Context, botID int64) error
}

// BotService 负责在线请求路径：Bot CRUD、聊天历史查询、消息落库唤醒与停止广播。
type BotService struct {
	repo     botStore
	waker    botWaker
	canceler cancelPublisher
}

func NewBotService(repo botStore, waker botWaker, canceler cancelPublisher) *BotService {
	return &BotService{
		repo:     repo,
		waker:    waker,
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

// SendMessage 在同一事务内保存用户消息与待执行任务，随后异步唤醒归属节点。
// 返回落库后的 chat_history.id；即使唤醒信号发送失败，任务也已持久化在数据库，兜底扫库会自动恢复执行。
func (sv *BotService) SendMessage(ctx context.Context, userID, botID int64, prompt string) (int64, error) {
	slog.Info("收到用户消息", "content", prompt, "botID", botID, "userID", userID)
	row := ChatHistory{BotID: botID, Role: RoleUser, Source: SourceUser, Content: prompt}
	job := BotJob{BotID: botID, UserID: userID, Source: SourceUser, Content: prompt, Status: JobStatusPending}
	if err := sv.repo.CreateUserMessageAndJob(ctx, &row, &job, maxPendingJobsPerBot); err != nil {
		if errors.Is(err, queue.ErrBusy) {
			return 0, err
		}
		slog.Error("保存用户消息与任务失败", "botID", botID, "userID", userID, "err", err)
		return 0, ErrAppendChatHistory
	}

	if err := sv.waker.Wake(ctx, botID); err != nil {
		slog.Warn("发送 bot 唤醒信号失败，等待兜底扫库恢复", "botID", botID, "userID", userID, "jobID", job.ID, "err", err)
		return row.ID, nil
	}
	slog.Info("用户任务已落库并唤醒节点", "botID", botID, "userID", userID, "historyID", row.ID, "jobID", job.ID)
	return row.ID, nil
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
	return rowsToVOs(botID, rows)
}

// HistorySince 返回 id > afterID 的有序事件列表，供 /stream 补齐断线或先 Send 后 Stream 期间已落库的事件。
func (sv *BotService) HistorySince(ctx context.Context, botID, afterID int64) ([]core.ChatEventVO, error) {
	rows, err := sv.repo.ListHistorySince(ctx, botID, afterID)
	if err != nil {
		slog.Error("按游标加载对话历史失败", "botID", botID, "afterID", afterID, "err", err)
		return nil, err
	}
	return rowsToVOs(botID, rows)
}

func rowsToVOs(botID int64, rows []ChatHistory) ([]core.ChatEventVO, error) {
	vos := make([]core.ChatEventVO, 0, len(rows))
	for _, row := range rows {
		vo, err := rowToVO(row)
		if err != nil {
			slog.Error("转换对话历史失败", "botID", botID, "historyID", row.ID, "err", err)
			return nil, err
		}
		if vo != nil {
			vo.ID = row.ID
			vo.BotID = botID
			vo.Source = row.Source
			vo.At = row.CreatedAt
			vos = append(vos, *vo)
		}
	}
	return vos, nil
}
