package memory

import (
	"errors"
	"strconv"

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
	res, err := h.service.List(c.Request.Context(), middleware.UserID(c))
	if err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, res)
}

func (h *Handler) Create(c *gin.Context) {
	var req struct {
		Kind    string `json:"kind"`
		Content string `json:"content"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "请求参数不合法"})
		return
	}
	mem, err := h.service.Create(c.Request.Context(), middleware.UserID(c), req.Kind, req.Content)
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, mem)
}

func (h *Handler) Update(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("memory_id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(400, gin.H{"error": "无效的 memory_id"})
		return
	}
	var req struct {
		Content string `json:"content"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "请求参数不合法"})
		return
	}
	err = h.service.Update(c.Request.Context(), middleware.UserID(c), id, req.Content)
	switch {
	case errors.Is(err, ErrNotFound):
		c.JSON(404, gin.H{"error": err.Error()})
	case err != nil:
		c.JSON(400, gin.H{"error": err.Error()})
	default:
		c.Status(200)
	}
}

func (h *Handler) Delete(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("memory_id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(400, gin.H{"error": "无效的 memory_id"})
		return
	}
	err = h.service.Delete(c.Request.Context(), middleware.UserID(c), id)
	switch {
	case errors.Is(err, ErrNotFound):
		c.JSON(404, gin.H{"error": err.Error()})
	case err != nil:
		c.JSON(400, gin.H{"error": err.Error()})
	default:
		c.Status(200)
	}
}

func (h *Handler) UpdateSoul(c *gin.Context) {
	var req struct {
		Content string `json:"content"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "请求参数不合法"})
		return
	}
	soul, isCustom, err := h.service.UpdateSoul(c.Request.Context(), middleware.UserID(c), req.Content)
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"soul": soul, "is_custom_soul": isCustom})
}
