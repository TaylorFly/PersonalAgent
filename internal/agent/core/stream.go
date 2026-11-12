package core

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/openai/openai-go/v3"
)

type EventType string

// 事件类型就是 SSE 上的 type 字段，前端只认这四个值。
// 注意它们是「流事件」，不是消息的 role：tool_call 落库后 role 是 assistant。
const (
	EventToolCall   EventType = "tool_call"   // assistant 决定调工具
	EventToolResult EventType = "tool_result" // 工具执行完的结果
	EventAnswer     EventType = "answer"      // 最终回答
	EventError      EventType = "error"

	EventUser   EventType = "user"   // 用户
	EventMemory EventType = "memory" // 记忆更新完成的一个信号
)

type ChatEvent struct {
	Type  EventType
	BotID int64

	Answer     string
	ToolCall   openai.ChatCompletionMessageToolCallUnion
	ToolName   string
	ToolResult openai.ChatCompletionMessageParamUnion
	Error      string
}

type ChatEventVO struct {
	Type    EventType `json:"type"`
	BotID   int64     `json:"bot_id"`
	Payload string    `json:"payload"`
	At      time.Time `json:"at"`
}

func NewToolCall(toolCall openai.ChatCompletionMessageToolCallUnion, botID int64) ChatEvent {
	return ChatEvent{Type: EventToolCall, ToolCall: toolCall, BotID: botID}
}
func NewToolResult(toolName string, toolMessage openai.ChatCompletionMessageParamUnion, botID int64) ChatEvent {
	return ChatEvent{Type: EventToolResult, ToolName: toolName, ToolResult: toolMessage, BotID: botID}
}
func NewError(err error, botID int64) ChatEvent {
	return ChatEvent{Type: EventError, Error: err.Error(), BotID: botID}
}
func NewAnswer(content string, botID int64) ChatEvent {
	return ChatEvent{Type: EventAnswer, Answer: content, BotID: botID}
}

func (ev ChatEventVO) IsFinal() bool {
	return ev.Type == EventAnswer || ev.Type == EventError
}

func ToolResultOf(msg openai.ChatCompletionMessageParamUnion) (content, toolCallID string) {
	raw, err := json.Marshal(msg)
	if err != nil {
		return "", ""
	}
	var v struct {
		Content    string `json:"content"`
		ToolCallID string `json:"tool_call_id"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return "", ""
	}
	return v.Content, v.ToolCallID
}

type EventBus struct {
	mu   sync.Mutex
	subs map[int64]map[chan ChatEventVO]struct{} // Bot -> 可能对应多条连接
}

func NewEventBus() *EventBus {
	return &EventBus{subs: make(map[int64]map[chan ChatEventVO]struct{})}
}

func (bus *EventBus) Subscribe(botID int64) (chan ChatEventVO, func()) {
	ch := make(chan ChatEventVO, 64)
	bus.mu.Lock()

	if bus.subs[botID] == nil {
		bus.subs[botID] = map[chan ChatEventVO]struct{}{}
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

func (bus *EventBus) Publish(botID int64, ev ChatEventVO) {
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
