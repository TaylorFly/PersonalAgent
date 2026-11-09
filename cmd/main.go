package main

import (
	"gin-learn/internal/agent"
	"gin-learn/internal/agent/core"
	"gin-learn/internal/bot"
	"gin-learn/internal/router"
	"gin-learn/internal/user"
	"gin-learn/internal/util"
	"log"
	"os"

	"github.com/joho/godotenv"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

const secret = "gin-learn-secret-fdkki89rqwehufuas69ry3gqsfd"

func main() {
	_ = godotenv.Load() // 没 .env 就用已有环境变量
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("缺少环境变量 DATABASE_URL")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatal(err)
	}

	cred, err := agent.NewCredential()
	bus := core.NewEventBus()
	agent := agent.NewAgent(cred, bus)

	manager, _ := util.NewManager(secret)
	userRepo := user.NewUserRepository(db)
	userService := user.NewUserService(userRepo, manager)
	userHandler := user.NewUserHandler(userService)

	botRepo := bot.NewBotRepository(db)
	botService := bot.NewBotService(botRepo, agent)
	botHandler := bot.NewBotHandler(botService, agent, bus)

	routerDeps := router.Deps{
		User:    userHandler,
		Bot:     botHandler,
		Manager: manager,
	}
	r := router.NewRouter(&routerDeps)

	log.Fatal(r.Run(":8080"))
}
