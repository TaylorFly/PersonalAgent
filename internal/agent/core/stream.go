package core

import (
	"sync"

	"github.com/openai/openai-go/v3"
)

type ChatEvent struct {
	Type    string `json:"type"`
	Payload any    `json:"payload"`
	BotID   int64  `json:"user_id"`
}

func NewToolCall(toolcall openai.ChatCompletionMessageToolCallUnion, botID int64) ChatEvent {
	content := map[string]string{
		"tool_id":        toolcall.ID,
		"tool_name":      toolcall.Function.Name,
		"tool_arguments": toolcall.Function.Arguments,
	}
	return ChatEvent{"tool_call", content, botID}
}
func NewToolResponse(toolResp, toolID, toolName string, botID int64) ChatEvent {
	content := map[string]string{
		"tool_id":   toolID,
		"tool_name": toolName,
		"tool_resp": toolResp,
	}
	return ChatEvent{"tool_resp", content, botID}
}
func NewError(err error, botID int64) ChatEvent {
	return ChatEvent{"error", err.Error(), botID}
}
func NewFinalOutput(content string, botID int64) ChatEvent {
	return ChatEvent{"output", content, botID}
}

// IsFinal：这一轮 agent 已经结束（正常答完或报错），SSE 可以收尾了。
// 注意别把 tool_call / tool_resp 算进来，它们只是中间过程。
func (ev ChatEvent) IsFinal() bool {
	return ev.Type == "output" || ev.Type == "error"
}

type EventBus struct {
	mu   sync.Mutex
	subs map[int64]map[chan ChatEvent]struct{} // Bot -> 可能对应多条连接
}

func NewEventBus() *EventBus {
	return &EventBus{subs: make(map[int64]map[chan ChatEvent]struct{})}
}

func (bus *EventBus) Subscribe(botID int64) (chan ChatEvent, func()) {
	ch := make(chan ChatEvent, 64)
	bus.mu.Lock()

	if bus.subs[botID] == nil {
		bus.subs[botID] = map[chan ChatEvent]struct{}{}
	}
	bus.subs[botID][ch] = struct{}{}

	bus.mu.Unlock()

	// cancel 从 subs 中移除这个channel并关闭
	return ch, func() {
		bus.mu.Lock()
		delete(bus.subs[botID], ch)
		close(ch)
		bus.mu.Unlock()
	}
}

func (bus *EventBus) Publish(botID int64, ev ChatEvent) {
	bus.mu.Lock()
	defer bus.mu.Unlock()

	// 向多个订阅的客户端发送该消息
	for ch := range bus.subs[botID] {
		select {
		case ch <- ev:
		default:
		}
	}
}
