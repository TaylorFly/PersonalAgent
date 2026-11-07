package router

import (
	"gin-learn/internal/handler"
	"gin-learn/internal/middleware"
	"gin-learn/internal/util"

	"github.com/gin-gonic/gin"
)

func NewRouter(h *handler.UserHandler, manager *util.Manager) *gin.Engine {
	r := gin.Default()

	api := r.Group("/api/user")

	api.POST("/login", h.Login)
	api.POST("/register", h.Register)

	protected := api.Group("")
	protected.Use(middleware.JWTAuth(manager))
	{
		protected.GET("/get/:id", h.GetByID)
	}
	return r
}
