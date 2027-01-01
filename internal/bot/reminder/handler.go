package reminder

import (
	"errors"
	"strconv"
	"strings"

	"swift/internal/middleware"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) List(c *gin.Context) {
	var botID int64
	if raw := strings.TrimSpace(c.Query("bot_id")); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			c.JSON(400, gin.H{"error": "无效的 bot_id"})
			return
		}
		botID = id
	}
	tasks, err := h.service.List(c.Request.Context(), middleware.UserID(c), botID)
	if err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, tasks)
}

func (h *Handler) Create(c *gin.Context) {
	var req struct {
		BotID  int64  `json:"bot_id"`
		At     string `json:"at"`
		Cron   string `json:"cron"`
		Delay  string `json:"delay"`
		Prompt string `json:"prompt"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "请求参数不合法"})
		return
	}
	task, err := h.service.Create(c.Request.Context(), middleware.UserID(c), req.BotID, CreateArgs{
		At:     req.At,
		Cron:   req.Cron,
		Delay:  req.Delay,
		Prompt: req.Prompt,
	})
	switch {
	case errors.Is(err, ErrBotNotFound):
		c.JSON(404, gin.H{"error": err.Error()})
	case err != nil:
		c.JSON(400, gin.H{"error": err.Error()})
	default:
		c.JSON(200, task)
	}
}

func (h *Handler) Update(c *gin.Context) {
	taskID, err := strconv.ParseInt(c.Param("task_id"), 10, 64)
	if err != nil || taskID <= 0 {
		c.JSON(400, gin.H{"error": "无效的 task_id"})
		return
	}
	var req struct {
		Prompt  string `json:"prompt"`
		At      string `json:"at"`
		Cron    string `json:"cron"`
		Delay   string `json:"delay"`
		Enabled *bool  `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "请求参数不合法"})
		return
	}
	task, err := h.service.Update(c.Request.Context(), middleware.UserID(c), UpdateArgs{
		ID:      taskID,
		Prompt:  req.Prompt,
		At:      req.At,
		Cron:    req.Cron,
		Delay:   req.Delay,
		Enabled: req.Enabled,
	})
	switch {
	case errors.Is(err, ErrNotFound):
		c.JSON(404, gin.H{"error": err.Error()})
	case err != nil:
		c.JSON(400, gin.H{"error": err.Error()})
	default:
		c.JSON(200, task)
	}
}

func (h *Handler) Delete(c *gin.Context) {
	taskID, err := strconv.ParseInt(c.Param("task_id"), 10, 64)
	if err != nil || taskID <= 0 {
		c.JSON(400, gin.H{"error": "无效的 task_id"})
		return
	}
	err = h.service.Delete(c.Request.Context(), middleware.UserID(c), taskID)
	switch {
	case errors.Is(err, ErrNotFound):
		c.JSON(404, gin.H{"error": err.Error()})
	case err != nil:
		c.JSON(400, gin.H{"error": err.Error()})
	default:
		c.Status(200)
	}
}
