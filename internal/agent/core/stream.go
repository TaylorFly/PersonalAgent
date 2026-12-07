package core

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/openai/openai-go/v3"
	"github.com/redis/go-redis/v9"
)

type EventType string

// 事件类型就是 SSE 上的 type 字段，前端只认这四个值。
// 注意它们是「流事件」，不是消息的 role：tool_call 落库后 role 是 assistant。
const (
	EventToolCall   EventType = "tool_call"   // assistant 决定调工具
	EventToolResult EventType = "tool_result" // 工具执行完的结果
	EventAnswer     EventType = "answer"      // 最终回答
	EventError      EventType = "error"

	EventUser EventType = "user" // 用户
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
	Source  string    `json:"source,omitempty"` // user | cron（历史里区分谁触发的）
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

// EventBus 负责按 botID 扇出实时聊天事件。
// 当传入 Redis 客户端时，Publish 通过 Redis Pub/Sub 跨节点广播，
// 本地每个 bot 仅保留一条 Redis 订阅，再分发给本机所有 SSE 连接。
type EventBus struct {
	rdb *redis.Client

	mu        sync.Mutex
	subs      map[int64]map[chan ChatEventVO]struct{} // Bot -> 本机订阅通道集合
	redisSubs map[int64]context.CancelFunc            // Bot -> 取消对应的 Redis 订阅协程
}

// NewEventBus 创建事件总线；rdb 为 nil 时退化为纯进程内事件总线（便于单测）。
func NewEventBus(rdb *redis.Client) *EventBus {
	return &EventBus{
		rdb:       rdb,
		subs:      make(map[int64]map[chan ChatEventVO]struct{}),
		redisSubs: make(map[int64]context.CancelFunc),
	}
}

func eventsChannel(botID int64) string {
	return fmt.Sprintf("bot:events:%d", botID)
}

// Subscribe 订阅一个 bot 的事件。断线重连不补发：前端会重新拉一次 /history。
// 每台机器只管自己连接着的SSE
func (bus *EventBus) Subscribe(botID int64) (chan ChatEventVO, func()) {
	// 为botId插入一个 ChatEventVO 的 channel
	ch := make(chan ChatEventVO, 64)

	bus.mu.Lock()
	if bus.subs[botID] == nil {
		bus.subs[botID] = map[chan ChatEventVO]struct{}{}
	}
	bus.subs[botID][ch] = struct{}{}

	// 同一 bot 在本机有多个标签页订阅时，只建立一条 Redis 订阅
	if bus.rdb != nil && bus.redisSubs[botID] == nil {
		subCtx, cancelSub := context.WithCancel(context.Background())
		bus.redisSubs[botID] = cancelSub
		go bus.listenRedis(subCtx, botID)
	}
	bus.mu.Unlock()

	return ch, func() {
		bus.mu.Lock()
		defer bus.mu.Unlock()

		delete(bus.subs[botID], ch)
		close(ch)

		if len(bus.subs[botID]) == 0 {
			delete(bus.subs, botID)
			if cancelSub, ok := bus.redisSubs[botID]; ok {
				cancelSub()
				delete(bus.redisSubs, botID)
			}
		}
	}
}

func (bus *EventBus) listenRedis(ctx context.Context, botID int64) {
	pubsub := bus.rdb.Subscribe(ctx, eventsChannel(botID))
	defer pubsub.Close()

	ch := pubsub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			var ev ChatEventVO
			if err := json.Unmarshal([]byte(msg.Payload), &ev); err != nil {
				slog.Warn("解析跨节点 SSE 事件失败", "botID", botID, "err", err)
				continue
			}
			bus.dispatchLocal(botID, ev)
		}
	}
}

func (bus *EventBus) Publish(botID int64, ev ChatEventVO) {
	if bus.rdb == nil {
		bus.dispatchLocal(botID, ev)
		return
	}

	raw, err := json.Marshal(ev)
	if err != nil {
		slog.Warn("序列化 SSE 事件失败", "botID", botID, "type", ev.Type, "err", err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := bus.rdb.Publish(ctx, eventsChannel(botID), raw).Err(); err != nil {
		slog.Warn("发布跨节点 SSE 事件失败", "botID", botID, "type", ev.Type, "err", err)
	}
}

func (bus *EventBus) dispatchLocal(botID int64, ev ChatEventVO) {
	bus.mu.Lock()
	defer bus.mu.Unlock()

	// 向多个订阅该 channel 的客户端发送
	for ch := range bus.subs[botID] {
		select {
		case ch <- ev:
		default: // 慢客户端：丢弃，重连后会重新拉历史
		}
	}
}
