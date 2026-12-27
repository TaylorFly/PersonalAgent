package bot

import (
	"context"
	"errors"
	"gin-learn/internal/agent/core"
	"gin-learn/internal/agent/queue"
	"gin-learn/internal/middleware"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-contrib/sse"
	"github.com/gin-gonic/gin"
)

type BotHandler struct {
	browsing *Browsing
	service  *BotService
	bus      *core.EventBus
}

func NewBotHandler(service *BotService, bus *core.EventBus, browsing *Browsing) *BotHandler {
	return &BotHandler{service: service, bus: bus, browsing: browsing}
}

func (h *BotHandler) Create(c *gin.Context) {
	var req CreateBotRequest
	if err := c.ShouldBind(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	userID := middleware.UserID(c)
	ret, err := h.service.CreateBot(c.Request.Context(), userID, req.BotName)
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{
		"id": ret.ID,
	})
}

func (h *BotHandler) ListBots(c *gin.Context) {
	userID := middleware.UserID(c)
	bots, err := h.service.ListBots(c.Request.Context(), userID)
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, bots)
}

func (h *BotHandler) RemoveBot(c *gin.Context) {
	botID := middleware.BotID(c)
	userID := middleware.UserID(c)
	err := h.service.RemoveBot(c.Request.Context(), userID, botID)
	switch {
	case errors.Is(err, ErrBotNotFound):
		c.JSON(404, gin.H{"error": err.Error()})
	case err != nil:
		c.JSON(400, gin.H{"error": err.Error()})
	default:
		c.Status(200)
	}
}

// History 返回一条 bot 的完整聊天记录（payload 已截断），刷新页面后用它还原对话。
func (h *BotHandler) History(c *gin.Context) {
	botID := middleware.BotID(c)
	userID := middleware.UserID(c)
	vos, err := h.service.History(c.Request.Context(), userID, botID, -1) // -1 = 全部
	switch {
	case errors.Is(err, ErrBotNotFound):
		c.JSON(404, gin.H{"error": err.Error()})
	case err != nil:
		c.JSON(400, gin.H{"error": err.Error()})
	default:
		c.JSON(200, vos)
	}
}

// Stream 订阅一个 bot 的实时事件。只订阅、不触发 agent——
// 发消息走 /bot/send，这样页面开着的时候也能收到定时任务的事件。
// 支持通过查询参数 after_id=<lastID> 或请求头 Last-Event-ID 断点续传：
//  1. 先订阅 EventBus 并等待 Redis SUBSCRIBE 确认，缓冲期间新产生的实时事件；
//  2. 再查库补齐 id > afterID 的已落库事件并顺序推送，记录最大 lastSentID；
//  3. 最后消费实时流，凡是 ev.ID > 0 且 ev.ID <= lastSentID 的去重丢弃。
func (h *BotHandler) Stream(c *gin.Context) {
	botID := middleware.BotID(c)

	afterID, hasCursor, err := parseStreamCursor(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 1. 先订阅 EventBus（并等 Redis SUBSCRIBE 确认后再查库），期间实时事件先缓存在 ch 里
	ch, cancel, err := h.bus.Subscribe(c.Request.Context(), botID)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return
		}
		slog.Error("订阅 bot 事件总线失败", "botID", botID, "err", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "事件订阅失败，请稍后重试"})
		return
	}
	defer cancel()

	// 2. 带游标时查库补齐 Send 到 Stream 或断线期间已经落库的事件
	var (
		backlog    []core.ChatEventVO
		lastSentID int64
	)
	if hasCursor {
		lastSentID = afterID
		backlog, err = h.service.HistorySince(c.Request.Context(), botID, afterID)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return
			}
			slog.Error("补齐流式历史事件失败", "botID", botID, "afterID", afterID, "err", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "加载历史事件失败"})
			return
		}
	}

	// 立即刷出 SSE 响应头，客户端无需等到第一条事件即可确认订阅就绪
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Status(http.StatusOK)
	c.Writer.Flush()

	backlogIdx := 0
	// 返回true进入下一次调用，返回false则SSE停止
	c.Stream(func(w io.Writer) bool {
		for backlogIdx < len(backlog) {
			if c.Request.Context().Err() != nil {
				return false
			}
			ev := backlog[backlogIdx]
			backlogIdx++
			if backlogIdx == len(backlog) {
				backlog = nil
			}
			if ev.ID > 0 && ev.ID <= lastSentID {
				continue
			}
			if ev.ID > lastSentID {
				lastSentID = ev.ID
			}
			writeSSE(c, ev)
			return true
		}

		// 3. 放行实时流：按单调递增 ID 去重后正常推送
		for {
			select {
			case <-c.Request.Context().Done(): // 前端关闭SSE
				return false
			case ev, ok := <-ch:
				if !ok {
					return false
				}
				if ev.ID > 0 && ev.ID <= lastSentID {
					continue
				}
				if ev.ID > lastSentID {
					lastSentID = ev.ID
				}
				writeSSE(c, ev) // c.Stream 每轮自动 Flush
				return true     // 不再因为 answer/error 收尾：要一直听着，cron 随时会推
			}
		}
	})
}

func parseStreamCursor(c *gin.Context) (int64, bool, error) {
	if raw := strings.TrimSpace(c.Query("after_id")); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id < 0 {
			return 0, false, errors.New("无效的 after_id")
		}
		return id, true, nil
	}
	if raw := strings.TrimSpace(c.GetHeader("Last-Event-ID")); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id < 0 {
			return 0, false, errors.New("无效的 Last-Event-ID")
		}
		return id, true, nil
	}
	return 0, false, nil
}

func writeSSE(c *gin.Context, ev core.ChatEventVO) {
	msg := sse.Event{
		Event: "resp",
		Data:  ev,
	}
	if ev.ID > 0 {
		msg.Id = strconv.FormatInt(ev.ID, 10)
	}
	c.Render(-1, msg)
}

// Send 收消息入队，立刻返回 202。结果通过 /stream 推。
func (h *BotHandler) Send(c *gin.Context) {
	var req ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.UserPrompt) == "" {
		c.JSON(400, gin.H{"error": "需要 user_prompt"})
		return
	}
	userID := middleware.UserID(c)
	botID := middleware.BotID(c)

	historyID, err := h.service.SendMessage(c.Request.Context(), userID, botID, req.UserPrompt)
	switch {
	case errors.Is(err, queue.ErrBusy):
		c.JSON(429, gin.H{"error": "上一条还在跑，请稍后再发"})
	case errors.Is(err, ErrBotNotFound):
		c.JSON(404, gin.H{"error": err.Error()})
	case err != nil:
		c.JSON(400, gin.H{"error": err.Error()})
	default:
		c.JSON(202, gin.H{"ok": true, "id": historyID})
	}
}

// Stop 掐断正在跑的那条。
func (h *BotHandler) Stop(c *gin.Context) {
	botID := middleware.BotID(c)
	userID := middleware.UserID(c)
	err := h.service.Stop(c.Request.Context(), userID, botID)
	switch {
	case errors.Is(err, ErrBotNotFound):
		c.JSON(404, gin.H{"error": err.Error()})
	case err != nil:
		c.JSON(400, gin.H{"error": err.Error()})
	default:
		c.Status(202)
	}
}
