package bot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"gin-learn/internal/agent"
	"gin-learn/internal/agent/core"
	"gin-learn/internal/agent/queue"
	"gin-learn/internal/agent/sandbox"
	"gin-learn/internal/agent/tools"
	"gin-learn/internal/cluster"

	"github.com/openai/openai-go/v3"
)

type BotService struct {
	repo      *BotRepository
	agent     *agent.Agent
	bus       *core.EventBus
	queue     *queue.RabbitMQ
	sandboxes *sandbox.Manager
	coord     *cluster.Coordinator
}

// 全局同时跑几个 bot；单个 bot 内部因为队列本身就是串行的。
const (
	defaultRunConcurrency     = 4
	defaultSandboxIdleTimeout = 10 * time.Minute
)

// runConcurrency 读 RUN_CONCURRENCY，非法值退回默认值。
func runConcurrency() int {
	value := strings.TrimSpace(os.Getenv("RUN_CONCURRENCY"))
	if value == "" {
		return defaultRunConcurrency
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		slog.Warn("RUN_CONCURRENCY 不合法，使用默认并发数", "value", value, "concurrency", defaultRunConcurrency, "err", err)
		return defaultRunConcurrency
	}
	if n <= 0 {
		slog.Warn("RUN_CONCURRENCY 必须大于零，使用默认并发数", "value", value, "concurrency", defaultRunConcurrency)
		return defaultRunConcurrency
	}
	return n
}

// sandboxIdleTimeout 读 SANDBOX_IDLE_TIMEOUT，非法值退回默认值。
func sandboxIdleTimeout() time.Duration {
	value := strings.TrimSpace(os.Getenv("SANDBOX_IDLE_TIMEOUT"))
	if value == "" {
		return defaultSandboxIdleTimeout
	}
	d, err := time.ParseDuration(value)
	if err != nil || d <= 0 {
		slog.Warn("SANDBOX_IDLE_TIMEOUT 不合法，使用默认休眠超时", "value", value, "timeout", defaultSandboxIdleTimeout, "err", err)
		return defaultSandboxIdleTimeout
	}
	return d
}

func NewBotService(
	repo *BotRepository,
	agent *agent.Agent,
	bus *core.EventBus,
	mq *queue.RabbitMQ,
	sandboxes *sandbox.Manager,
	coord *cluster.Coordinator,
) *BotService {
	return &BotService{
		repo:      repo,
		agent:     agent,
		bus:       bus,
		queue:     mq,
		sandboxes: sandboxes,
		coord:     coord,
	}
}

// RunJobs 启动 RabbitMQ 消费者，实际执行仍复用 RunJob；空闲超时后回调 HibernateBot 归档休眠。
func (sv *BotService) RunJobs(ctx context.Context) error {
	return sv.queue.Run(ctx, runConcurrency(), sandboxIdleTimeout(), sv.RunJob, sv.HibernateBot)
}

func (sv *BotService) CreateBot(ctx context.Context, userID int64, botName string) (*Bot, error) {
	var bot Bot
	bot.UserID = userID
	bot.Name = botName
	bot.SystemPrompt = agent.SystemPrompt // 所有 bot 共用同一句，不接受外部传入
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

func (sv *BotService) SendMessage(ctx context.Context, userID, botID int64, source, prompt string) error {
	// 将该消息放入队列中
	return sv.enqueue(ctx, queue.Job{BotID: botID, UserID: userID, Source: source, Content: prompt})
}

func (sv *BotService) enqueue(ctx context.Context, job queue.Job) error {
	if job.Source == SourceCron {
		if err := sv.queue.Push(ctx, job); err != nil {
			return err // 调度器记录 taskID 和原始错误。
		}
		slog.Info("定时任务已入队", "content", job.Content, "botID", job.BotID, "userID", job.UserID)
		return nil
	}
	slog.Info("收到用户消息", "content", job.Content, "botID", job.BotID, "userID", job.UserID)
	row := ChatHistory{BotID: job.BotID, Role: RoleUser, Source: job.Source, Content: job.Content}
	// DB中新增该用户消息
	if err := sv.repo.AppendHistory(ctx, &row); err != nil {
		slog.Error("保存用户消息失败", "botID", job.BotID, "userID", job.UserID, "err", err)
		return ErrAppendChatHistory
	}
	// 队列中新增该job,agent会从后台取
	if err := sv.queue.Push(ctx, job); err != nil {
		slog.Error("用户消息入队失败", "botID", job.BotID, "userID", job.UserID, "historyID", row.ID, "err", err)
		// 如果入队失败，则从db中删除
		if rollbackErr := sv.repo.DeleteHistory(ctx, row.ID); rollbackErr != nil {
			slog.Error("回滚用户消息失败", "botID", job.BotID, "historyID", row.ID, "err", rollbackErr)
		}
		return err
	}
	slog.Info("用户消息已入队", "botID", job.BotID, "userID", job.UserID, "historyID", row.ID)
	return nil
}

// 任务队列的回调函数
// 初始化Service的时候就设置队列的run为这个方法，从lane中取job，执行job的就是这个方法
func (sv *BotService) RunJob(ctx context.Context, job queue.Job) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	started := time.Now()
	logger := slog.With("botID", job.BotID, "userID", job.UserID, "source", job.Source)
	logger.Info("开始执行 bot 任务")

	// 定时任务实际触发时才写入历史并推送前端。
	if job.Source == SourceCron {
		row := ChatHistory{BotID: job.BotID, Role: RoleUser, Source: job.Source, Content: job.Content}
		if err := sv.repo.AppendHistory(ctx, &row); err != nil {
			logger.Error("保存定时任务消息失败", "err", err)
			return
		}
		sv.publish(ctx, core.ChatEvent{Type: core.EventUser, Answer: job.Content, BotID: job.BotID})
	}

	// 获取或冷启动恢复容器；对话结束后不销毁容器，留给高频多轮对话直接复用
	box, err := sv.sandboxes.Acquire(ctx, strconv.FormatInt(job.BotID, 10))
	if err != nil {
		logger.Error("启动沙箱失败", "err", err)
		sv.publish(ctx, core.NewError(errors.New("启动沙箱失败"), job.BotID))
		return
	}

	// tools
	reg := tools.NewSandboxRegistry(box)
	// tools中加一个reminder工具
	sv.RegisterRemind(job.BotID, reg) // 用户说"提醒我…"时 agent 自己排一条
	// 历史、压缩、prompt 拼装全在 agent 里：这里只给原料和存储位置
	err = sv.agent.Run(ctx, agent.RunSpec{
		BotID:     job.BotID,
		Reg:       reg,
		Workspace: box.Workspace(),
		Question:  job.Content,
		Store:     historyStore{repo: sv.repo, botID: job.BotID},
	}, func(ce core.ChatEvent) {
		// 用户点了"停止"或超时：别把 context canceled 这种原始错误甩给前端
		if ce.Type == core.EventError && ctx.Err() != nil {
			ce = core.NewError(errors.New("已停止"), job.BotID)
		}
		sv.publish(ctx, ce)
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

	// 对话结束：让 agent 自己判断要不要记点什么（失败只记日志，不影响对话）。
	// 留在 worker 里是为了和对话串行——两个 run 同时改记忆文件会互相覆盖。
	// 代价是下一个任务要多等十几秒，先接受。
	if err := sv.agent.RefineMemory(ctx, reg, job.BotID, sv.transcript(ctx, job.BotID)); err != nil {
		if ctx.Err() != nil {
			logger.Debug("整理记忆已中止", "err", err)
		} else {
			logger.Warn("整理记忆失败", "err", err)
		}
	}
	logger.Debug("bot 任务执行结束", "duration", time.Since(started))
}

// HibernateBot 在会话空闲超时后触发：销毁容器、打包上传 OSS、清理本地目录并释放节点映射。
func (sv *BotService) HibernateBot(botID int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	sessionID := strconv.FormatInt(botID, 10)
	if err := sv.sandboxes.Hibernate(ctx, sessionID); err != nil {
		slog.Error("休眠 bot 沙箱失败，保留本地目录与路由", "botID", botID, "err", err)
		return
	}
	if err := sv.coord.ReleaseBot(ctx, botID); err != nil {
		slog.Warn("释放 bot 节点映射失败", "botID", botID, "err", err)
	}
}

// Stop 通过 Redis Pub/Sub 广播停止指令，使实际持有该 bot 的节点中断当前任务。
func (sv *BotService) Stop(ctx context.Context, userID, botID int64) error {
	slog.Info("收到停止 bot 请求", "userID", userID, "botID", botID)
	return sv.coord.PublishCancel(ctx, botID)
}

// publish 把一次 agent 事件推给前端，并落进 chat_history。
func (sv *BotService) publish(ctx context.Context, ev core.ChatEvent) {
	vo := core.ChatEventVO{Type: ev.Type, BotID: ev.BotID, Payload: displayPayload(ev), At: time.Now()}
	sv.bus.Publish(ev.BotID, vo)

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
		// 工具结果是一个 openai 消息联合体，拆出正文和 tool_call_id 分开存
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

	if err := sv.repo.AppendHistory(ctx, &chatHistory); err != nil {
		slog.Error("追加对话历史失败", "botID", botID, "eventType", ev.Type, "err", err)
	}
}

// voPayloadLimit 是推给前端的摘要上限（字符数）。完整内容只进库，
// SSE 上只传这一段，避免工具输出（可能是整份文件）把带宽吃光。
const voPayloadLimit = 100

// truncatePayload 按 rune 截断，否则 payload[:100] 会把汉字切成半个字。
func truncatePayload(s string) string {
	return truncate(s, voPayloadLimit)
}

// truncate 按 rune 截断后接省略号，避免把汉字切半个。
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// displayPayload 决定一次事件在前端气泡里显示什么，和 LoadPrompts 里的 rowToPrompt 保持一致。
func displayPayload(ev core.ChatEvent) string {
	var s string
	switch ev.Type {
	case core.EventToolCall:
		s = ev.ToolCall.Function.Name + ": " + ev.ToolCall.Function.Arguments
	case core.EventToolResult:
		s, _ = core.ToolResultOf(ev.ToolResult)
	case core.EventAnswer, core.EventUser:
		s = ev.Answer
	case core.EventError:
		s = ev.Error
	}
	if ev.Type == core.EventAnswer {
		return s
	} else {
		return truncatePayload(s)
	}
}

// transcript 把最近的对话压成纯文本给记忆整理任务。
// 单条截断，跳过 system 和空内容：一份工具输出可能几十 KB，
// 不截断的话这次整理比对话本身还贵。
func (sv *BotService) transcript(ctx context.Context, botID int64) string {
	rows, err := sv.repo.ListHistory(ctx, botID, 20)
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

// LoadPrompts 一次拿两样东西：
//   - vos：给前端还原聊天记录的事件列表，payload 已截断（和实时推流同一个形状）
//   - prompts：给模型的完整上下文，内容不截断，tool_calls / tool_call_id 原样还原
//
// 两者分开返回是因为服务端不能拿截断过的历史去请求模型，
// 而前端也不需要为了显示 100 字把整份工具输出拉下来。
func (sv *BotService) LoadPrompts(ctx context.Context, userID, botID int64, limit int) ([]core.ChatEventVO, []agent.Prompt, error) {
	rows, err := sv.repo.ListHistory(ctx, botID, limit)
	if err != nil {
		slog.Error("加载对话历史失败", "userID", userID, "botID", botID, "limit", limit, "err", err)
		return nil, nil, err
	}
	// 截断可能刚好切在一轮工具调用中间：开头孤立的 tool 消息没了对应的 tool_call，模型会直接报错
	for len(rows) > 0 && rows[0].Role == RoleTool {
		rows = rows[1:]
	}

	vos := make([]core.ChatEventVO, 0, len(rows))
	prompts := make([]agent.Prompt, 0, len(rows))
	for _, row := range rows {
		vo, prompt, err := rowToPrompt(row)
		if err != nil {
			slog.Error("转换对话历史失败", "botID", botID, "historyID", row.ID, "err", err)
			return nil, nil, err
		}
		if vo != nil { // system 消息不显示在聊天记录里
			vo.BotID = botID
			vo.Source = row.Source
			vo.At = row.CreatedAt
			vos = append(vos, *vo)
		}
		prompts = append(prompts, prompt)
	}
	return vos, prompts, nil
}

// rowToPrompt 是 SendMessage 的逆操作：一行 chat_history -> 一条前端事件 + 一条 prompt。
// 前端事件里的 payload 截断（只用于显示），prompt 里是全文。
func rowToPrompt(row ChatHistory) (*core.ChatEventVO, agent.Prompt, error) {
	switch row.Role {
	case RoleUser:
		vo := core.ChatEventVO{Type: core.EventUser, Payload: truncatePayload(row.Content)}
		return &vo, openai.UserMessage(row.Content), nil
	case RoleTool:
		var payload struct {
			ToolCallID string `json:"tool_call_id"`
		}
		if err := json.Unmarshal(row.Payload, &payload); err != nil || payload.ToolCallID == "" {
			return nil, agent.Prompt{}, fmt.Errorf("tool 消息 id=%d 缺少 tool_call_id", row.ID)
		}
		vo := core.ChatEventVO{Type: core.EventToolResult, Payload: truncatePayload(row.Content)}
		return &vo, openai.ToolMessage(agent.Truncate(row.Content, agent.ToolResultChars), payload.ToolCallID), nil
	case RoleAssistant:
		msg := openai.ChatCompletionMessageParamOfAssistant(row.Content)
		var payload struct {
			ToolCalls []struct {
				ID       string `json:"id"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		}
		if len(row.Payload) > 0 {
			if err := json.Unmarshal(row.Payload, &payload); err != nil {
				return nil, agent.Prompt{}, fmt.Errorf("assistant 消息 id=%d 的 payload 解析失败: %w", row.ID, err)
			}
		}
		// Final Answer
		if len(payload.ToolCalls) == 0 {
			vo := core.ChatEventVO{Type: core.EventAnswer, Payload: row.Content}
			return &vo, msg, nil
		}
		for _, tc := range payload.ToolCalls {
			msg.OfAssistant.ToolCalls = append(msg.OfAssistant.ToolCalls, openai.ChatCompletionMessageToolCallUnionParam{
				OfFunction: &openai.ChatCompletionMessageFunctionToolCallParam{
					ID:       tc.ID,
					Function: openai.ChatCompletionMessageFunctionToolCallFunctionParam{Name: tc.Function.Name, Arguments: tc.Function.Arguments},
				},
			})
		}
		// 一行里可能有多个 tool_call，前端只给了一个 payload 字段，先取第一个显示
		first := payload.ToolCalls[0]
		vo := core.ChatEventVO{Type: core.EventToolCall, Payload: truncatePayload(first.Function.Name + ": " + first.Function.Arguments)}
		return &vo, msg, nil
	default:
		return nil, agent.Prompt{}, fmt.Errorf("未知的消息角色 %q（id=%d）", row.Role, row.ID)
	}
}
