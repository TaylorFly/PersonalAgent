package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"gin-learn/internal/agent"
	"gin-learn/internal/agent/core"
	"gin-learn/internal/agent/queue"
	"gin-learn/internal/bot"
	"gin-learn/internal/router"
	"gin-learn/internal/user"
	"gin-learn/internal/util"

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
	if err != nil {
		fmt.Println("创建LLM凭证出错")
		return
	}
	bus := core.NewEventBus()
	agent := agent.NewAgent(cred)

	manager, _ := util.NewManager(secret)
	userRepo := user.NewUserRepository(db)
	userService := user.NewUserService(userRepo, manager)
	userHandler := user.NewUserHandler(userService)

	botRepo := bot.NewBotRepository(db)

	//创建一个MQ
	jobQueue, err := queue.NewRabbitMQ(os.Getenv("RABBITMQ_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer jobQueue.Close()

	botService := bot.NewBotService(botRepo, agent, bus, jobQueue)
	botHandler := bot.NewBotHandler(botService, bus)

	go func() {
		// service调用mq中的消费者监听job队列中的任务
		if err := botService.RunJobs(context.Background()); err != nil {
			log.Printf("RabbitMQ 消费者退出: %v", err)
		}
	}()

	// 定时任务：每 30 秒扫一次 bot_tasks，到点的塞进 bot 的队列
	scheduler := bot.NewScheduler(botRepo, botService)
	go scheduler.Run(context.Background())

	routerDeps := router.Deps{
		User:    userHandler,
		Bot:     botHandler,
		Manager: manager,
	}
	r := router.NewRouter(&routerDeps)

	log.Fatal(r.Run(":8080"))
}
