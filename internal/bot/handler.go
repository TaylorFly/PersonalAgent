package bot

import (
	"errors"
	"strconv"

	"github.com/gin-gonic/gin"
)

type BotHandler struct {
	service *BotService
}

func NewBotHandler(service *BotService) *BotHandler {
	return &BotHandler{service: service}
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
