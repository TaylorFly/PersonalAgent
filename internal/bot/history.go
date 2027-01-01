package bot

import (
	"encoding/json"
	"fmt"

	"swift/internal/agent"
	"swift/internal/agent/core"
	botbrowser "swift/internal/bot/browser"

	"github.com/openai/openai-go/v3"
)

// voPayloadLimit 是推给前端的摘要上限（字符数）。完整内容只进库，
// SSE 上只传这一段，避免工具输出把带宽吃光。
const voPayloadLimit = 100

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

// displayPayload 决定一次事件在前端气泡里显示什么，和 rowToVO 保持一致。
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
	}
	return truncatePayload(s)
}

type assistantToolCallsPayload struct {
	Browser   bool `json:"browser"`
	ToolCalls []struct {
		ID       string `json:"id"`
		Function struct {
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		} `json:"function"`
	} `json:"tool_calls"`
}

func parseAssistantToolCalls(row ChatHistory) (assistantToolCallsPayload, error) {
	var payload assistantToolCallsPayload
	if len(row.Payload) == 0 {
		return payload, nil
	}
	if err := json.Unmarshal(row.Payload, &payload); err != nil {
		return payload, fmt.Errorf("assistant 消息 id=%d 的 payload 解析失败: %w", row.ID, err)
	}
	return payload, nil
}

// rowToVO 把一行 chat_history 转成前端展示事件（payload 已截断），并复用 chat_history.id 作为事件 ID。
func rowToVO(row ChatHistory) (*core.ChatEventVO, error) {
	var vo *core.ChatEventVO
	switch row.Role {
	case RoleSystem:
		return nil, nil
	case RoleUser:
		vo = &core.ChatEventVO{Type: core.EventUser, Payload: truncatePayload(row.Content)}
	case RoleTool:
		vo = &core.ChatEventVO{Type: core.EventToolResult, Browser: botbrowser.IsPayload(row.Payload), Payload: truncatePayload(row.Content)}
	case RoleAssistant:
		payload, err := parseAssistantToolCalls(row)
		if err != nil {
			return nil, err
		}
		if len(payload.ToolCalls) == 0 {
			vo = &core.ChatEventVO{Type: core.EventAnswer, Payload: row.Content}
		} else {
			first := payload.ToolCalls[0]
			vo = &core.ChatEventVO{
				Type:    core.EventToolCall,
				Payload: truncatePayload(first.Function.Name + ": " + first.Function.Arguments),
			}
		}
		vo.Browser = payload.Browser
	default:
		return nil, fmt.Errorf("未知的消息角色 %q（id=%d）", row.Role, row.ID)
	}
	vo.ID = row.ID
	vo.BotID = row.BotID
	vo.Source = row.Source
	vo.At = row.CreatedAt
	return vo, nil
}

// rowToPrompt 把一行 chat_history 转成发给模型的完整消息（内容不截断，保留 tool_calls / tool_call_id）。
func rowToPrompt(row ChatHistory) (agent.Prompt, error) {
	switch row.Role {
	case RoleUser:
		return openai.UserMessage(row.Content), nil
	case RoleTool:
		var payload struct {
			ToolCallID string `json:"tool_call_id"`
		}
		if err := json.Unmarshal(row.Payload, &payload); err != nil || payload.ToolCallID == "" {
			return agent.Prompt{}, fmt.Errorf("tool 消息 id=%d 缺少 tool_call_id", row.ID)
		}
		return openai.ToolMessage(agent.Truncate(row.Content, agent.ToolResultChars), payload.ToolCallID), nil
	case RoleAssistant:
		msg := openai.ChatCompletionMessageParamOfAssistant(row.Content)
		payload, err := parseAssistantToolCalls(row)
		if err != nil {
			return agent.Prompt{}, err
		}
		for _, tc := range payload.ToolCalls {
			msg.OfAssistant.ToolCalls = append(msg.OfAssistant.ToolCalls, openai.ChatCompletionMessageToolCallUnionParam{
				OfFunction: &openai.ChatCompletionMessageFunctionToolCallParam{
					ID:       tc.ID,
					Function: openai.ChatCompletionMessageFunctionToolCallFunctionParam{Name: tc.Function.Name, Arguments: tc.Function.Arguments},
				},
			})
		}
		return msg, nil
	default:
		return agent.Prompt{}, fmt.Errorf("未知的消息角色 %q（id=%d）", row.Role, row.ID)
	}
}
