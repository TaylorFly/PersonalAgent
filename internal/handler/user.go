package handler

import (
	"errors"
	"gin-learn/internal/exception"
	"gin-learn/internal/model"
	"gin-learn/internal/service"

	"github.com/gin-gonic/gin"
)

type UserHandler struct {
	s *service.UserService
}

func NewUserHandler(s *service.UserService) *UserHandler {
	return &UserHandler{s}
}

func (h *UserHandler) GetByID(c *gin.Context) {
	id, exists := c.Get("X-User-ID")
	if !exists {
		c.JSON(400, gin.H{"error": "invalid id"})
		return
	}
	user, err := h.s.GetByID(c.Request.Context(), id.(int64))
	if errors.Is(err, exception.ErrUserNotFound) {
		c.JSON(400, gin.H{"error": "user not found"})
		return
	}
	c.JSON(200, user)
}

func (h *UserHandler) GetAll(c *gin.Context) {
	users, err := h.s.GetAll(c.Request.Context())
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, users)
}

func (h *UserHandler) Register(c *gin.Context) {
	var req model.UserRegisterRequest
	if err := c.ShouldBind(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	err := h.s.Register(c.Request.Context(), &req)
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"message": "ok"})
}

func (h *UserHandler) Login(c *gin.Context) {
	var req model.UserLoginRequest
	if err := c.ShouldBind(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	token, err := h.s.Login(c.Request.Context(), &req)
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"token": token})
}
