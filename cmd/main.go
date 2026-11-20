package main

import (
	"context"
	"log/slog"
	"os"
	"strings"

	"gin-learn/internal/agent"
	"gin-learn/internal/agent/core"
	"gin-learn/internal/agent/queue"
	"gin-learn/internal/bot"
	"gin-learn/internal/router"
	"gin-learn/internal/user"
	"gin-learn/internal/util"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

const defaultHTTPAddr = ":8080"

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{AddSource: true})))
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		slog.Error("缺少环境变量", "config", "DATABASE_URL")
		os.Exit(1)
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		slog.Error("连接数据库失败", "err", err)
		os.Exit(1)
	}
	slog.Info("数据库连接已建立")

	jwtSecret := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	if jwtSecret == "" {
		slog.Error("缺少环境变量 JWT_SECRET（至少 32 字节，可用 openssl rand -hex 32 生成）", "config", "JWT_SECRET")
		os.Exit(1)
	}

	cred, err := agent.NewCredential()
	if err != nil {
		slog.Error("加载模型配置失败", "err", err)
		os.Exit(1)
	}
	bus := core.NewEventBus()
	ag := agent.NewAgent(cred)

	manager, err := util.NewManager(jwtSecret)
	if err != nil {
		slog.Error("初始化 JWT 失败", "err", err)
		os.Exit(1)
	}
	userRepo := user.NewUserRepository(db)
	userService := user.NewUserService(userRepo, manager)
	userHandler := user.NewUserHandler(userService)

	botRepo := bot.NewBotRepository(db)

	//创建一个MQ
	jobQueue, err := queue.NewRabbitMQ(os.Getenv("RABBITMQ_URL"))
	if err != nil {
		slog.Error("初始化 RabbitMQ 失败", "err", err)
		os.Exit(1)
	}
	slog.Info("RabbitMQ 初始化完成")
	defer func() {
		if err := jobQueue.Close(); err != nil {
			slog.Warn("关闭 RabbitMQ 连接失败", "err", err)
		}
	}()

	botService := bot.NewBotService(botRepo, ag, bus, jobQueue)
	botHandler := bot.NewBotHandler(botService, bus)

	go func() {
		// service调用mq中的消费者监听job队列中的任务
		if err := botService.RunJobs(context.Background()); err != nil {
			slog.Error("RabbitMQ 消费者退出", "err", err)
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
	slog.Info("HTTP 服务监听", "addr", addr)
	if err := r.Run(addr); err != nil {
		slog.Error("HTTP 服务启动失败", "addr", addr, "err", err)
		os.Exit(1)
	}
}
