package router

import (
	"gin-learn/internal/bot"
	"gin-learn/internal/middleware"
	"gin-learn/internal/user"
	"gin-learn/internal/util"

	"github.com/gin-gonic/gin"
)

type Deps struct {
	User    *user.UserHandler
	Bot     *bot.BotHandler
	Manager *util.Manager
}

func NewRouter(deps *Deps) *gin.Engine {
	r := gin.Default()

	user := r.Group("/api/user")

	user.POST("/login", deps.User.Login)
	user.POST("/register", deps.User.Register)

	protectedUser := user.Group("")
	protectedUser.Use(middleware.JWTAuth(deps.Manager))
	{
		protectedUser.GET("/get/:id", deps.User.GetByID)
	}

	bot := r.Group("/api/bot")
	bot.Use(middleware.JWTAuth(deps.Manager))
	{
		bot.POST("/create", deps.Bot.Create)
		bot.GET("/list_bots", deps.Bot.ListBots)
		bot.DELETE("/remove", deps.Bot.RemoveBot)
		bot.GET("/history", deps.Bot.History)
		bot.GET("/stream", deps.Bot.Stream) // 只订阅，不触发 agent
		bot.POST("/send", deps.Bot.Send)
		bot.POST("/stop", deps.Bot.Stop) // 如果当前对话还在继续，stop结束之
	}

	return r
}
