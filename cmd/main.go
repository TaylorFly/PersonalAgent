package main

import (
	"context"
	"log"
	"os"
	"strings"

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

const defaultHTTPAddr = ":8080"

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

	jwtSecret := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	if jwtSecret == "" {
		log.Fatal("缺少环境变量 JWT_SECRET（至少 32 字节，可用 openssl rand -hex 32 生成）")
	}

	cred, err := agent.NewCredential()
	if err != nil {
		log.Fatal(err)
	}
	bus := core.NewEventBus()
	ag := agent.NewAgent(cred)

	manager, err := util.NewManager(jwtSecret)
	if err != nil {
		log.Fatal(err)
	}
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

	botService := bot.NewBotService(botRepo, ag, bus, jobQueue)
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

	addr := strings.TrimSpace(os.Getenv("HTTP_ADDR"))
	if addr == "" {
		addr = defaultHTTPAddr
	}
	log.Printf("HTTP 服务监听 %s", addr)
	log.Fatal(r.Run(addr))
}
