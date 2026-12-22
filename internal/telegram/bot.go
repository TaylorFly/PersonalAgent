// Package telegram 提供最简的 Telegram Bot 接入（Long Polling + 白名单 + 绑定单个 user/bot）。
// 使用标准库 net/http 直接调用 Telegram Bot API，无额外第三方依赖。
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"gin-learn/internal/agent/core"
	"gin-learn/internal/agent/queue"
)

const (
	defaultAPIBase     = "https://api.telegram.org"
	pollTimeoutSeconds = 30
	retryDelay         = 3 * time.Second
	maxMessageRunes    = 4096
)

// MessageHandler 由 bot.BotService 实现。
type MessageHandler interface {
	SendMessage(ctx context.Context, userID, botID int64, prompt string) (int64, error)
	Stop(ctx context.Context, userID, botID int64) error
}

// Config 描述最简单 Bot 绑定配置。
type Config struct {
	Token          string
	BaseURL        string // 留空使用 https://api.telegram.org，测试时可替换
	UserID         int64
	BotID          int64
	AllowedChatIDs []int64
}

// Bot 负责 Long Polling 收取 Telegram 消息并投递给 Agent，同时实现出站通知。
type Bot struct {
	token      string
	apiBase    string
	httpClient *http.Client
	userID     int64
	botID      int64
	allowed    map[int64]bool
	allowedIDs []int64
	handler    MessageHandler
}

func New(cfg Config, handler MessageHandler) *Bot {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" {
		base = defaultAPIBase
	}
	allowed := make(map[int64]bool, len(cfg.AllowedChatIDs))
	var ids []int64
	for _, id := range cfg.AllowedChatIDs {
		if !allowed[id] {
			allowed[id] = true
			ids = append(ids, id)
		}
	}
	token := strings.TrimSpace(cfg.Token)
	return &Bot{
		token:      token,
		apiBase:    fmt.Sprintf("%s/bot%s", base, token),
		httpClient: &http.Client{Timeout: (pollTimeoutSeconds + 15) * time.Second},
		userID:     cfg.UserID,
		botID:      cfg.BotID,
		allowed:    allowed,
		allowedIDs: ids,
		handler:    handler,
	}
}

// Run 启动 Long Polling 循环，直到 ctx 取消。
// 注意：同一个 TG_BOT_TOKEN 同时只能有一个进程执行 getUpdates。
func (b *Bot) Run(ctx context.Context) {
	slog.Info("Telegram Bot 轮询已启动", "botID", b.botID, "userID", b.userID, "allowedChats", len(b.allowedIDs))
	var offset int64
	for {
		if ctx.Err() != nil {
			slog.Info("Telegram Bot 轮询已停止")
			return
		}
		updates, err := b.getUpdates(ctx, offset)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Warn("拉取 Telegram 更新失败，稍后重试", "err", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(retryDelay):
			}
			continue
		}
		for _, u := range updates {
			if u.UpdateID >= offset {
				offset = u.UpdateID + 1
			}
			if u.Message != nil {
				b.handleMessage(ctx, u.Message)
			}
		}
	}
}

// Notify 将指定 bot 的最终回复或错误推送到白名单 chat_id。
func (b *Bot) Notify(ctx context.Context, botID int64, ev core.ChatEventVO) {
	if b == nil || botID != b.botID || len(b.allowedIDs) == 0 {
		return
	}
	var text string
	switch ev.Type {
	case core.EventAnswer:
		text = ev.Payload
	case core.EventError:
		text = "出错了：" + ev.Payload
	default:
		return
	}
	if strings.TrimSpace(text) == "" {
		return
	}
	for _, chatID := range b.allowedIDs {
		if err := b.sendText(ctx, chatID, text); err != nil {
			slog.Warn("推送 Telegram 消息失败", "chatID", chatID, "botID", botID, "err", err)
		}
	}
}

func (b *Bot) handleMessage(ctx context.Context, msg *tgMessage) {
	text := strings.TrimSpace(msg.Text)
	if text == "" {
		return
	}
	chatID := msg.Chat.ID

	if len(b.allowed) == 0 {
		slog.Info("收到 Telegram 消息，但未配置 TG_ALLOWED_CHAT_IDS", "chatID", chatID)
		_ = b.sendText(ctx, chatID, fmt.Sprintf("你的 chat_id 是 %d，请把它填入 .env 的 TG_ALLOWED_CHAT_IDS 后重启服务。", chatID))
		return
	}
	if !b.allowed[chatID] {
		slog.Warn("忽略未授权的 Telegram 消息", "chatID", chatID)
		return
	}

	switch {
	case text == "/start":
		_ = b.sendText(ctx, chatID, "已连接，直接发消息即可对话；发送 /stop 可中断当前任务。")
	case text == "/stop":
		if err := b.handler.Stop(ctx, b.userID, b.botID); err != nil {
			_ = b.sendText(ctx, chatID, "停止失败："+err.Error())
			return
		}
		_ = b.sendText(ctx, chatID, "已发送停止指令。")
	default:
		if _, err := b.handler.SendMessage(ctx, b.userID, b.botID, text); err != nil {
			if errors.Is(err, queue.ErrBusy) {
				_ = b.sendText(ctx, chatID, "上一条还在跑，等它答完再发。")
				return
			}
			slog.Error("Telegram 消息入队失败", "chatID", chatID, "botID", b.botID, "err", err)
			_ = b.sendText(ctx, chatID, "发送失败，请稍后重试。")
			return
		}
		_ = b.call(ctx, "sendChatAction", map[string]any{
			"chat_id": chatID,
			"action":  "typing",
		}, nil)
	}
}

type tgUpdate struct {
	UpdateID int64      `json:"update_id"`
	Message  *tgMessage `json:"message"`
}

type tgMessage struct {
	Chat struct {
		ID int64 `json:"id"`
	} `json:"chat"`
	Text string `json:"text"`
}

func (b *Bot) getUpdates(ctx context.Context, offset int64) ([]tgUpdate, error) {
	var updates []tgUpdate
	err := b.call(ctx, "getUpdates", map[string]any{
		"offset":          offset,
		"timeout":         pollTimeoutSeconds,
		"allowed_updates": []string{"message"},
	}, &updates)
	return updates, err
}

func (b *Bot) sendText(ctx context.Context, chatID int64, text string) error {
	for _, chunk := range splitChunks(text, maxMessageRunes) {
		if err := b.call(ctx, "sendMessage", map[string]any{
			"chat_id": chatID,
			"text":    chunk,
		}, nil); err != nil {
			return err
		}
	}
	return nil
}

func (b *Bot) call(ctx context.Context, method string, body any, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.apiBase+"/"+method, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return b.redactErr(err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	var envelope struct {
		OK          bool            `json:"ok"`
		Result      json.RawMessage `json:"result"`
		Description string          `json:"description"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return fmt.Errorf("telegram %s HTTP %d 响应解析失败: %w", method, resp.StatusCode, err)
	}
	if !envelope.OK || resp.StatusCode >= 400 {
		return fmt.Errorf("telegram %s 失败 (HTTP %d): %s", method, resp.StatusCode, envelope.Description)
	}
	if out != nil && len(envelope.Result) > 0 {
		return json.Unmarshal(envelope.Result, out)
	}
	return nil
}

// redactErr 去掉 net/http 错误 URL 里携带的 bot token，避免写入日志。
func (b *Bot) redactErr(err error) error {
	if err == nil || b.token == "" {
		return err
	}
	msg := strings.ReplaceAll(err.Error(), b.token, "<REDACTED>")
	return errors.New(msg)
}

func splitChunks(s string, maxRunes int) []string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return []string{s}
	}
	var chunks []string
	for len(runes) > 0 {
		if len(runes) <= maxRunes {
			chunks = append(chunks, string(runes))
			break
		}
		cut := maxRunes
		for i := maxRunes - 1; i >= maxRunes/2; i-- {
			if runes[i] == '\n' {
				cut = i + 1
				break
			}
		}
		chunks = append(chunks, string(runes[:cut]))
		runes = runes[cut:]
	}
	return chunks
}
