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

// 事件类型对应 SSE 的 type 字段。预览通知仅实时发送。
// 注意它们是「流事件」，不是消息的 role：tool_call 落库后 role 是 assistant。
const (
	EventToolCall   EventType = "tool_call"   // assistant 决定调工具
	EventToolResult EventType = "tool_result" // 工具执行完的结果
	EventAnswer     EventType = "answer"      // 最终回答
	EventError      EventType = "error"

	EventBrowserPreview EventType = "browser_preview"
	EventUser           EventType = "user" // 用户
)

type ChatEvent struct {
	Type  EventType
	BotID int64

	Browser    bool // 浏览器产生的事件，标记脱敏后的历史来源
	Answer     string
	ToolCall   openai.ChatCompletionMessageToolCallUnion
	ToolName   string
	ToolResult openai.ChatCompletionMessageParamUnion
	Error      string
}

type ChatEventVO struct {
	Browser bool      `json:"browser,omitempty"`
	ID      int64     `json:"id,omitempty"`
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

const (
	subscriberBufferSize = 128
	subscribeAckTimeout  = 5 * time.Second
)

type redisSub struct {
	cancel context.CancelFunc
	ready  chan struct{} // Receive 收到 SUBSCRIBE 确认或出错后关闭
	err    error
}

// EventBus 负责按 botID 扇出实时聊天事件。
// 当传入 Redis 客户端时，Publish 通过 Redis Pub/Sub 跨节点广播，
// 本地每个 bot 仅保留一条 Redis 订阅，再分发给本机所有 SSE 连接。
type EventBus struct {
	rdb *redis.Client

	mu        sync.Mutex
	subs      map[int64]map[chan ChatEventVO]struct{} // Bot -> 本机订阅通道集合
	redisSubs map[int64]*redisSub                     // Bot -> 对应的 Redis 订阅状态
}

// NewEventBus 创建事件总线；rdb 为 nil 时退化为纯进程内事件总线（便于单测）。
func NewEventBus(rdb *redis.Client) *EventBus {
	return &EventBus{
		rdb:       rdb,
		subs:      make(map[int64]map[chan ChatEventVO]struct{}),
		redisSubs: make(map[int64]*redisSub),
	}
}

func eventsChannel(botID int64) string {
	return fmt.Sprintf("bot:events:%d", botID)
}

// Subscribe 订阅一个 bot 的实时事件。
// 若配置了 Redis，会先注册本地缓冲通道并等待 Redis 返回 SUBSCRIBE 确认后再返回，
// 保证调用方随后查库补齐历史时，期间新产生的实时事件已经安全缓存在 ch 里不会遗漏。
// 如果不等返回ACK就查询DB，那么可能在查询数据库之后还没有建立好订阅，之后新的消息没有意识到这个新的订阅导致消息丢失
func (bus *EventBus) Subscribe(ctx context.Context, botID int64) (chan ChatEventVO, func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}

	ch := make(chan ChatEventVO, subscriberBufferSize)

	bus.mu.Lock()
	if bus.subs[botID] == nil {
		bus.subs[botID] = map[chan ChatEventVO]struct{}{}
	}
	bus.subs[botID][ch] = struct{}{}

	// 同一 bot 在本机有多个标签页订阅时，只建立一条 Redis 订阅并共享就绪信号
	var sub *redisSub
	if bus.rdb != nil {
		sub = bus.redisSubs[botID]
		if sub == nil {
			subCtx, cancelSub := context.WithCancel(context.Background())
			sub = &redisSub{
				cancel: cancelSub,
				ready:  make(chan struct{}),
			}
			bus.redisSubs[botID] = sub
			go bus.listenRedis(subCtx, botID, sub)
		}
	}
	bus.mu.Unlock()

	var once sync.Once
	unsub := func() {
		once.Do(func() {
			bus.mu.Lock()
			defer bus.mu.Unlock()

			if m := bus.subs[botID]; m != nil {
				delete(m, ch)
				if len(m) == 0 {
					delete(bus.subs, botID)
					if cur := bus.redisSubs[botID]; cur != nil {
						cur.cancel()
						delete(bus.redisSubs, botID)
					}
				}
			}
			close(ch)
		})
	}

	if sub != nil {
		select {
		case <-sub.ready:
			if sub.err != nil {
				unsub()
				return nil, nil, sub.err
			}
		case <-ctx.Done():
			unsub()
			return nil, nil, ctx.Err()
		}
	}

	return ch, unsub, nil
}

func (bus *EventBus) listenRedis(ctx context.Context, botID int64, sub *redisSub) {
	defer sub.cancel()

	pubsub := bus.rdb.Subscribe(ctx, eventsChannel(botID))
	defer pubsub.Close()

	ackCtx, cancelAck := context.WithTimeout(ctx, subscribeAckTimeout)
	err := waitSubscribeAck(ackCtx, pubsub, func(msg *redis.Message) {
		bus.handleRedisMessage(botID, msg)
	})
	cancelAck()
	if err != nil {
		sub.err = err
		bus.clearRedisSub(botID, sub)
		close(sub.ready)
		return
	}
	close(sub.ready)

	ch := pubsub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				bus.clearRedisSub(botID, sub)
				return
			}
			bus.handleRedisMessage(botID, msg)
		}
	}
}

func waitSubscribeAck(ctx context.Context, pubsub *redis.PubSub, onMessage func(*redis.Message)) error {
	for {
		msg, err := pubsub.Receive(ctx)
		if err != nil {
			return err
		}
		switch v := msg.(type) {
		case *redis.Subscription:
			if v.Kind == "subscribe" {
				return nil
			}
		case *redis.Message:
			if onMessage != nil {
				onMessage(v)
			}
		}
	}
}

func (bus *EventBus) handleRedisMessage(botID int64, msg *redis.Message) {
	var ev ChatEventVO
	if err := json.Unmarshal([]byte(msg.Payload), &ev); err != nil {
		slog.Warn("解析跨节点 SSE 事件失败", "botID", botID, "err", err)
		return
	}
	bus.dispatchLocal(botID, ev)
}

func (bus *EventBus) clearRedisSub(botID int64, sub *redisSub) {
	bus.mu.Lock()
	if bus.redisSubs[botID] == sub {
		delete(bus.redisSubs, botID)
	}
	bus.mu.Unlock()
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
