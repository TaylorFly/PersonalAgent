package bot

import (
	"errors"
	"gin-learn/internal/agent/core"
	"gin-learn/internal/agent/queue"
	"io"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

type BotHandler struct {
	service *BotService
	bus     *core.EventBus
}

func NewBotHandler(service *BotService, bus *core.EventBus) *BotHandler {
	return &BotHandler{service: service, bus: bus}
}

// currentUserID 取 JWT 中间件写入的用户 id。
func currentUserID(c *gin.Context) (int64, bool) {
	v, ok := c.Get("X-User-ID")
	if !ok {
		return 0, false
	}
	id, ok := v.(int64)
	return id, ok && id > 0
}

func (h *BotHandler) Create(c *gin.Context) {
	var req CreateBotRequest
	if err := c.ShouldBind(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	userID, ok := currentUserID(c)
	if !ok {
		c.JSON(400, gin.H{"error": "invalid user id"})
		return
	}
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
	userID, ok := currentUserID(c)
	if !ok {
		c.JSON(400, gin.H{"error": "invalid user id"})
		return
	}
	bots, err := h.service.ListBots(c.Request.Context(), userID)
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, bots)
}

func (h *BotHandler) RemoveBot(c *gin.Context) {
	botID, exists := c.GetQuery("bot_id")
	if !exists {
		c.JSON(400, gin.H{
			"error": "需要包含bot_id",
		})
		return
	}
	id, err := strconv.ParseInt(botID, 10, 64)
	if err != nil {
		c.JSON(400, gin.H{
			"error": "bot_id需要是数字",
		})
		return
	}
	userID, ok := currentUserID(c)
	if !ok {
		c.JSON(400, gin.H{"error": "invalid user id"})
		return
	}
	err = h.service.RemoveBot(c.Request.Context(), userID, id)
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
	botID, exists := c.GetQuery("bot_id")
	if !exists {
		c.JSON(400, gin.H{"error": "需要包含bot_id"})
		return
	}
	id, err := strconv.ParseInt(botID, 10, 64)
	if err != nil {
		c.JSON(400, gin.H{"error": "bot_id需要是数字"})
		return
	}
	userID, ok := currentUserID(c)
	if !ok {
		c.JSON(400, gin.H{"error": "invalid user id"})
		return
	}
	vos, _, err := h.service.LoadPrompts(c.Request.Context(), userID, id, -1) // -1 = 全部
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
// 断线期间的缺口由前端重连后拉 /history 补齐，服务端不记流水。
func (h *BotHandler) Stream(c *gin.Context) {
	botID, exists := c.GetQuery("bot_id")
	if !exists {
		c.JSON(400, gin.H{"error": "需要包含bot_id"})
		return
	}
	id, err := strconv.ParseInt(botID, 10, 64)
	if err != nil {
		c.JSON(400, gin.H{"error": "bot_id需要是数字"})
		return
	}
	userID, ok := currentUserID(c)
	if !ok {
		c.JSON(400, gin.H{"error": "invalid user id"})
		return
	}
	if err := h.service.CheckOwner(c.Request.Context(), userID, id); err != nil {
		c.JSON(404, gin.H{"error": err.Error()})
		return
	}

	ch, cancel := h.bus.Subscribe(id)
	defer cancel()

	// 返回true进入下一次调用，返回false则SSE停止
	c.Stream(func(w io.Writer) bool {
		select {
		case <-c.Done(): // 前端关闭SSE
			return false
		case ev, ok := <-ch:
			if !ok {
				return false
			}
			c.SSEvent("resp", ev) // c.Stream 每轮自动 Flush
			return true           // 不再因为 answer/error 收尾：要一直听着，cron 随时会推
		}
	})
}

// Send 收消息入队，立刻返回 202。结果通过 /stream 推。
func (h *BotHandler) Send(c *gin.Context) {
	var req ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.BotID == 0 || strings.TrimSpace(req.UserPrompt) == "" {
		c.JSON(400, gin.H{"error": "需要 bot_id 和 user_prompt"})
		return
	}
	userID, ok := currentUserID(c)
	if !ok {
		c.JSON(400, gin.H{"error": "invalid user id"})
		return
	}

	err := h.service.SendMessage(c.Request.Context(), userID, req.BotID, SourceUser, req.UserPrompt)
	switch {
	case errors.Is(err, queue.ErrBusy):
		c.JSON(429, gin.H{"error": "上一条还在跑，请稍后再发"})
	case errors.Is(err, ErrBotNotFound):
		c.JSON(404, gin.H{"error": err.Error()})
	case err != nil:
		c.JSON(400, gin.H{"error": err.Error()})
	default:
		c.JSON(202, gin.H{"ok": true})
	}
}

// Stop 掐断正在跑的那条。
func (h *BotHandler) Stop(c *gin.Context) {
	botID, exists := c.GetQuery("bot_id")
	if !exists {
		c.JSON(400, gin.H{"error": "需要包含bot_id"})
		return
	}
	id, err := strconv.ParseInt(botID, 10, 64)
	if err != nil {
		c.JSON(400, gin.H{"error": "bot_id需要是数字"})
		return
	}
	userID, ok := currentUserID(c)
	if !ok {
		c.JSON(400, gin.H{"error": "invalid user id"})
		return
	}
	err = h.service.Stop(c.Request.Context(), userID, id)
	switch {
	case errors.Is(err, ErrBotNotFound):
		c.JSON(404, gin.H{"error": err.Error()})
	case err != nil:
		c.JSON(400, gin.H{"error": err.Error()})
	default:
		c.Status(202)
	}
}
