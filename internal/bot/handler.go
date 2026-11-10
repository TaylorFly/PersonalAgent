package bot

import (
	"context"
	"errors"
	"gin-learn/internal/agent"
	"gin-learn/internal/agent/core"
	"io"
	"strconv"

	"github.com/gin-gonic/gin"
)

type BotHandler struct {
	service *BotService
	agent   *agent.Agent
	bus     *core.EventBus
}

func NewBotHandler(service *BotService, agent *agent.Agent, bus *core.EventBus) *BotHandler {
	return &BotHandler{service: service, agent: agent, bus: bus}
}

func (h *BotHandler) Create(c *gin.Context) {
	var req CreateBotRequest
	if err := c.ShouldBind(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	userID, exists := c.Get("X-User-ID")
	if !exists {
		c.JSON(400, gin.H{"error": "invalid user id"})
		return
	}
	ret, err := h.service.CreateBot(c.Request.Context(), userID.(int64), req.BotName)
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{
		"id": ret.ID,
	})
}

func (h *BotHandler) ListBots(c *gin.Context) {
	id, exists := c.Get("X-User-ID")
	if !exists {
		c.JSON(400, gin.H{"error": "invalid user id"})
		return
	}
	bots, err := h.service.ListBots(c.Request.Context(), id.(int64))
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
	err = h.service.RemoveBot(c.Request.Context(), id)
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
	vos, _, err := h.service.LoadPrompts(c.Request.Context(), id, -1) // -1 = 全部
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, vos)
}

func (h *BotHandler) Stream(c *gin.Context) {
	botID, est1 := c.GetQuery("bot_id")
	userPrompt, est2 := c.GetQuery("user_prompt")
	if !est1 || !est2 {
		c.JSON(400, gin.H{
			"error": "Request Query Error",
		})
		return
	}

	id, err := strconv.ParseInt(botID, 10, 64)
	if err != nil {
		c.JSON(400, gin.H{
			"error": "bot id不是一个数字",
		})
		return
	}

	ch, cancel := h.bus.Subscribe(id)
	defer cancel()

	ctx := context.WithoutCancel(c.Request.Context())
	if err := h.service.StartAgent(ctx, id, userPrompt); err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}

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
			return !ev.IsFinal()  // output / error = 这一轮结束，收尾
		}
	})
}

func (h *BotHandler) LoadPrompts(c *gin.Context) {
	botID, est1 := c.GetQuery("bot_id")
	limit, est2 := c.GetQuery("limit")
	if !est1 || !est2 {
		c.JSON(400, gin.H{
			"error": "Request Query Error",
		})
		return
	}

	id, err1 := strconv.ParseInt(botID, 10, 64)
	lim, err2 := strconv.ParseInt(limit, 10, 32)
	if err1 != nil || err2 != nil {
		c.JSON(400, gin.H{
			"error": "bot_id/limit不是一个数字",
		})
		return
	}

	ret, _, err := h.service.LoadPrompts(c.Request.Context(), id, int(lim))
	if err != nil {
		c.JSON(500, gin.H{
			"error": err.Error(),
		})
		return
	}
	c.JSON(200, ret)
}
