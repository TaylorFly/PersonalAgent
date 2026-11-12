package bot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"gin-learn/internal/agent"
	"gin-learn/internal/agent/core"
	"gin-learn/internal/agent/sandbox"
	"gin-learn/internal/agent/tools"

	"github.com/openai/openai-go/v3"
)

type BotService struct {
	repo  *BotRepository
	agent *agent.Agent
	bus   *core.EventBus
}

func NewBotService(repo *BotRepository, agent *agent.Agent, bus *core.EventBus) *BotService {
	return &BotService{repo: repo, agent: agent, bus: bus}
}

func (sv *BotService) CreateBot(ctx context.Context, userID int64, botName string) (*Bot, error) {
	var bot Bot
	bot.UserID = userID
	bot.Name = botName
	bot.SystemPrompt = agent.SystemPrompt // 所有 bot 共用同一句，不接受外部传入
	err := sv.repo.CreateBot(ctx, &bot)
	return &bot, err
}

func (sv *BotService) ListBots(ctx context.Context, userID int64) ([]*Bot, error) {
	return sv.repo.ListBots(ctx, userID)
}

func (sv *BotService) RemoveBot(ctx context.Context, botID int64) error {
	return sv.repo.RemoveBot(ctx, botID)
}

func (sv *BotService) StartAgent(ctx context.Context, botID int64, userPrompt string) error {
	// 先确认 bot 存在，别为一个不存在的 id 去起容器
	if _, err := sv.repo.GetBot(ctx, botID); err != nil {
		return err
	}

	box, err := sandbox.Start(ctx, strconv.FormatUint(uint64(botID), 10), agent.MemorySeed())
	if err != nil {
		return errors.New("启动沙箱失败")
	}

	// 保存用户消息
	{
		chatHistory := ChatHistory{
			BotID:   botID,
			Role:    "user",
			Content: userPrompt,
		}
		sv.repo.AppendHistory(ctx, &chatHistory)
	}

	reg := tools.NewSandboxRegistry(box)
	go func() {
		defer box.Close()

		_, history, err := sv.LoadPrompts(ctx, botID, -1)
		if err != nil {
			log.Printf("bot %d 加载历史失败: %v", botID, err)
			return
		}

		runSpec := agent.RunSpec{
			BotID:   botID,
			Prompts: buildPrompts(box.Workspace(), userPrompt, history),
			Reg:     reg,
		}

		sv.agent.Run(ctx, runSpec, func(ce core.ChatEvent) {
			sv.SendMessage(ctx, botID, ce)
		})

		// 对话结束：让 agent 自己判断要不要记点什么（失败只记日志，不影响对话）
		if err := sv.agent.RefineMemory(ctx, reg, botID, sv.transcript(ctx, botID)); err != nil {
			log.Printf("bot %d 整理记忆失败: %v", botID, err)
		}
	}()
	return nil
}

// SendMessage 把一次 agent 事件推给前端，并落进 chat_history。
func (sv *BotService) SendMessage(ctx context.Context, botID int64, ev core.ChatEvent) {
	vo := core.ChatEventVO{Type: ev.Type, BotID: botID, Payload: displayPayload(ev), At: time.Now()}
	sv.bus.Publish(ev.BotID, vo)

	chatHistory := ChatHistory{BotID: botID}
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
			log.Printf("bot %d 序列化 tool_call 失败: %v", botID, err)
			return
		}
		chatHistory.Payload = payload
	case core.EventToolResult:
		// 工具结果是一个 openai 消息联合体，拆出正文和 tool_call_id 分开存
		content, callID := core.ToolResultOf(ev.ToolResult)
		if callID == "" {
			log.Printf("bot %d 工具结果缺少 tool_call_id，丢弃", botID)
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
		log.Printf("bot %d 追加对话历史失败: %v", botID, err)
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
	case core.EventAnswer:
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

// buildPrompts 组装一次请求的 messages：
//
//	[稳定的一句话 system][历史][记忆块 system][这次的问题]
//
// 记忆块每轮现读、现拼、不落库：历史部分是纯追加的缓存前缀，
// 变化的只有末尾那一小块。
func buildPrompts(workspace, question string, history []agent.Prompt) []agent.Prompt {
	// history 的最后一条就是刚存进 chat_history 的这次提问，尾部会单独放，这里摘掉
	if n := len(history); n > 0 {
		history = history[:n-1]
	}

	prompts := make([]agent.Prompt, 0, len(history)+3)
	prompts = append(prompts, openai.SystemMessage(agent.SystemPrompt))

	// 历史里万一混进 system 行（旧数据、手工插入），这里必须丢掉：
	// system 只由 slot 0 和下面的记忆块提供，多一份就是互相打架的指令。
	for _, p := range history {
		if p.OfSystem != nil {
			continue
		}
		prompts = append(prompts, p)
	}

	soul, memoryEntries, userEntries := agent.ReadMemory(workspace)
	if block := agent.BuildMemoryBlock(soul, memoryEntries, userEntries); block != "" {
		prompts = append(prompts, openai.SystemMessage(block))
	}
	return append(prompts, openai.UserMessage(question))
}

// LoadPrompts 一次拿两样东西：
//   - vos：给前端还原聊天记录的事件列表，payload 已截断（和实时推流同一个形状）
//   - prompts：给模型的完整上下文，内容不截断，tool_calls / tool_call_id 原样还原
//
// 两者分开返回是因为服务端不能拿截断过的历史去请求模型，
// 而前端也不需要为了显示 100 字把整份工具输出拉下来。
func (sv *BotService) LoadPrompts(ctx context.Context, botID int64, limit int) ([]core.ChatEventVO, []agent.Prompt, error) {
	rows, err := sv.repo.ListHistory(ctx, botID, limit)
	if err != nil {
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
			return nil, nil, err
		}
		if vo != nil { // system 消息不显示在聊天记录里
			vo.BotID = botID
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
		return &vo, openai.ToolMessage(row.Content, payload.ToolCallID), nil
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
