package bot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"gin-learn/internal/agent"
	"gin-learn/internal/agent/core"
	"gin-learn/internal/agent/queue"
	"gin-learn/internal/agent/sandbox"
	"gin-learn/internal/agent/tools"
)

type workerStore interface {
	taskStore
	contextStore
	AppendHistory(ctx context.Context, chatHistory *ChatHistory) error
	ListHistory(ctx context.Context, botID int64, limit int) ([]ChatHistory, error)
}

type botReleaser interface {
	ReleaseBot(ctx context.Context, botID int64) error
}

// Worker 负责后台任务消费、沙箱获取与休眠、Agent 执行、事件推送与历史落库。
type Worker struct {
	repo        workerStore
	agent       *agent.Agent
	bus         *core.EventBus
	queue       *queue.RabbitMQ
	sandboxes   *sandbox.Manager
	releaser    botReleaser
	concurrency int
	idleTimeout time.Duration
}

func NewWorker(
	repo workerStore,
	ag *agent.Agent,
	bus *core.EventBus,
	mq *queue.RabbitMQ,
	sandboxes *sandbox.Manager,
	releaser botReleaser,
	concurrency int,
	idleTimeout time.Duration,
) *Worker {
	return &Worker{
		repo:        repo,
		agent:       ag,
		bus:         bus,
		queue:       mq,
		sandboxes:   sandboxes,
		releaser:    releaser,
		concurrency: concurrency,
		idleTimeout: idleTimeout,
	}
}

// Run 启动 RabbitMQ 消费者；单个 bot 空闲超时后回调 HibernateBot 归档休眠。
func (w *Worker) Run(ctx context.Context) error {
	return w.queue.Run(ctx, w.concurrency, w.idleTimeout, w.RunJob, w.HibernateBot)
}

// RunJob 执行一条 bot 任务（用户消息或定时提醒）。
func (w *Worker) RunJob(ctx context.Context, job queue.Job) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	started := time.Now()
	logger := slog.With("botID", job.BotID, "userID", job.UserID, "source", job.Source)
	logger.Info("开始执行 bot 任务")

	// 定时任务实际触发时才写入历史并推送前端。
	if job.Source == SourceCron {
		row := ChatHistory{BotID: job.BotID, Role: RoleUser, Source: job.Source, Content: job.Content}
		if err := w.repo.AppendHistory(ctx, &row); err != nil {
			logger.Error("保存定时任务消息失败", "err", err)
			return
		}
		w.publish(ctx, core.ChatEvent{Type: core.EventUser, Answer: job.Content, BotID: job.BotID})
	}

	// 获取或冷启动恢复容器；对话结束后不销毁容器，留给高频多轮对话直接复用
	box, err := w.sandboxes.Acquire(ctx, strconv.FormatInt(job.BotID, 10))
	if err != nil {
		logger.Error("启动沙箱失败", "err", err)
		w.publish(ctx, core.NewError(errors.New("启动沙箱失败"), job.BotID))
		return
	}

	reg := tools.NewSandboxRegistry(box)
	registerRemind(w.repo, job.BotID, reg)

	err = w.agent.Run(ctx, agent.RunSpec{
		BotID:     job.BotID,
		Reg:       reg,
		Workspace: box.Workspace(),
		Question:  job.Content,
		Store:     historyStore{repo: w.repo, botID: job.BotID},
	}, func(ce core.ChatEvent) {
		if ce.Type == core.EventError && ctx.Err() != nil {
			ce = core.NewError(errors.New("已停止"), job.BotID)
		}
		w.publish(ctx, ce)
	})
	if err != nil {
		switch ctx.Err() {
		case context.Canceled:
			logger.Info("bot 对话已取消", "duration", time.Since(started), "err", err)
		case context.DeadlineExceeded:
			logger.Warn("bot 对话超时", "duration", time.Since(started), "err", err)
		default:
			logger.Error("bot 运行失败", "duration", time.Since(started), "err", err)
		}
	} else {
		logger.Info("bot 对话完成", "duration", time.Since(started))
	}

	// 对话结束后整理长期记忆，留在 worker 内与对话串行，避免并发写记忆文件冲突。
	if err := w.agent.RefineMemory(ctx, reg, job.BotID, w.transcript(ctx, job.BotID)); err != nil {
		if ctx.Err() != nil {
			logger.Debug("整理记忆已中止", "err", err)
		} else {
			logger.Warn("整理记忆失败", "err", err)
		}
	}
	logger.Debug("bot 任务执行结束", "duration", time.Since(started))
}

// HibernateBot 在会话空闲超时后触发：销毁容器、打包上传 OSS、清理本地目录并释放节点映射。
func (w *Worker) HibernateBot(botID int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	sessionID := strconv.FormatInt(botID, 10)
	if err := w.sandboxes.Hibernate(ctx, sessionID); err != nil {
		slog.Error("休眠 bot 沙箱失败，保留本地目录与路由", "botID", botID, "err", err)
		return
	}
	if err := w.releaser.ReleaseBot(ctx, botID); err != nil {
		slog.Warn("释放 bot 节点映射失败", "botID", botID, "err", err)
	}
}

// publish 把一次 agent 事件推给前端，并落进 chat_history。
func (w *Worker) publish(ctx context.Context, ev core.ChatEvent) {
	vo := core.ChatEventVO{Type: ev.Type, BotID: ev.BotID, Payload: displayPayload(ev), At: time.Now()}
	w.bus.Publish(ev.BotID, vo)

	botID := ev.BotID
	chatHistory := ChatHistory{BotID: botID, Source: SourceUser}
	switch ev.Type {
	case core.EventToolCall:
		chatHistory.Role = RoleAssistant
		// 只保留 OpenAI 认的四个键：直接 Marshal ev.ToolCall 会多带 custom/JSON 等字段，回传时可能被拒
		payload, err := json.Marshal(map[string]any{"tool_calls": []any{map[string]any{
			"id":   ev.ToolCall.ID,
			"type": ev.ToolCall.Type,
			"function": map[string]string{
				"name":      ev.ToolCall.Function.Name,
				"arguments": ev.ToolCall.Function.Arguments,
			},
		}}})
		if err != nil {
			slog.Error("序列化工具调用失败", "botID", botID, "toolCallID", ev.ToolCall.ID, "err", err)
			return
		}
		chatHistory.Payload = payload
	case core.EventToolResult:
		content, callID := core.ToolResultOf(ev.ToolResult)
		if callID == "" {
			slog.Warn("工具结果缺少 tool_call_id，丢弃", "botID", botID, "tool", ev.ToolName)
			return
		}
		chatHistory.Role = RoleTool
		chatHistory.Content = content
		if payload, err := json.Marshal(map[string]string{"tool_call_id": callID}); err == nil {
			chatHistory.Payload = payload
		}
	case core.EventAnswer:
		chatHistory.Role = RoleAssistant
		chatHistory.Content = ev.Answer
	default:
		return
	}

	if err := w.repo.AppendHistory(ctx, &chatHistory); err != nil {
		slog.Error("追加对话历史失败", "botID", botID, "eventType", ev.Type, "err", err)
	}
}

// transcript 把最近的对话压成纯文本给记忆整理任务。
func (w *Worker) transcript(ctx context.Context, botID int64) string {
	rows, err := w.repo.ListHistory(ctx, botID, 20)
	if err != nil {
		if ctx.Err() != nil {
			slog.Debug("读取记忆整理对话已中止", "botID", botID, "err", err)
		} else {
			slog.Warn("读取记忆整理对话失败", "botID", botID, "err", err)
		}
		return ""
	}
	var b strings.Builder
	for _, row := range rows {
		if row.Role == RoleSystem || strings.TrimSpace(row.Content) == "" {
			continue
		}
		fmt.Fprintf(&b, "%s: %s\n", row.Role, truncate(row.Content, 500))
	}
	return b.String()
}
