package router

import (
	"swift/internal/bot"
	botbrowser "swift/internal/bot/browser"
	"swift/internal/bot/memory"
	"swift/internal/bot/reminder"
	"swift/internal/middleware"
	"swift/internal/user"
	"swift/internal/util"

	"github.com/gin-gonic/gin"
)

type Deps struct {
	User     *user.UserHandler
	Bot      *bot.BotHandler
	Browser  *botbrowser.Browsing
	Reminder *reminder.Handler
	Memory   *memory.Handler
	Repo     *bot.BotRepository
	Manager  *util.Manager
}

func NewRouter(deps *Deps) *gin.Engine {
	r := gin.Default()
	r.GET("/api/healthz", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})
	r.GET("/api/browser/control", deps.Browser.Control(deps.Manager))

	user := r.Group("/api/user")

	user.POST("/login", deps.User.Login)
	user.POST("/register", deps.User.Register)

	protectedUser := user.Group("")
	protectedUser.Use(middleware.JWTAuth(deps.Manager))
	{
		protectedUser.GET("/get", deps.User.GetByID)
	}

	bot := r.Group("/api/bot")
	bot.Use(middleware.JWTAuth(deps.Manager))
	{
		// 不针对具体 bot 的接口：创建、列出，只需要登录态
		bot.POST("/create", deps.Bot.Create)
		bot.GET("/list_bots", deps.Bot.ListBots)

		// 针对"某一个 bot"的接口：路径里的 :bot_id 是被寻址的资源，
		// 归属校验作为切面挂在这一层，handler 拿到的必然是自己的 bot
		owned := bot.Group("/:bot_id")
		owned.Use(middleware.BotOwner(deps.Repo))
		{
			owned.DELETE("/remove", deps.Bot.RemoveBot)
			owned.GET("/history", deps.Bot.History)
			owned.GET("/preview/:job/:epoch", deps.Browser.Preview)
			owned.GET("/stream", deps.Bot.Stream) // 只订阅，不触发 agent
			owned.POST("/send", deps.Bot.Send)
			owned.POST("/stop", deps.Bot.Stop) // 如果当前对话还在继续，stop结束之
		}
	}

	tasks := r.Group("/api/tasks")
	tasks.Use(middleware.JWTAuth(deps.Manager))
	{
		tasks.GET("", deps.Reminder.List)
		tasks.POST("", deps.Reminder.Create)
		tasks.PUT("/:task_id", deps.Reminder.Update)
		tasks.DELETE("/:task_id", deps.Reminder.Delete)
	}

	memories := r.Group("/api/memories")
	memories.Use(middleware.JWTAuth(deps.Manager))
	{
		memories.GET("", deps.Memory.List)
		memories.POST("", deps.Memory.Create)
		memories.PUT("/:memory_id", deps.Memory.Update)
		memories.DELETE("/:memory_id", deps.Memory.Delete)
	}

	r.PUT("/api/soul", middleware.JWTAuth(deps.Manager), deps.Memory.UpdateSoul)

	return r
}
