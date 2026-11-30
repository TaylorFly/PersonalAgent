package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"gin-learn/internal/agent"
	"gin-learn/internal/agent/core"
	"gin-learn/internal/agent/queue"
	"gin-learn/internal/agent/sandbox"
	"gin-learn/internal/bot"
	"gin-learn/internal/cluster"
	"gin-learn/internal/router"
	"gin-learn/internal/storage"
	"gin-learn/internal/user"
	"gin-learn/internal/util"

	"github.com/redis/go-redis/v9"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

const defaultHTTPAddr = ":8080"

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{AddSource: true})))

	// 优雅停机
	rootCtx, stopSignal := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignal()

	// MySQL
	db, err := gorm.Open(mysql.Open(mustEnv("DATABASE_URL")), &gorm.Config{})
	if err != nil {
		slog.Error("连接数据库失败", "err", err)
		os.Exit(1)
	}
	slog.Info("数据库连接已建立")

	jwtSecret := mustEnv("JWT_SECRET")

	// Redis
	rdb, err := initRedis(rootCtx)
	if err != nil {
		slog.Error("初始化 Redis 失败", "err", err)
		os.Exit(1)
	}
	defer func() {
		if err := rdb.Close(); err != nil {
			slog.Warn("关闭 Redis 连接失败", "err", err)
		}
	}()
	slog.Info("Redis 连接已建立", "addr", envOr("REDIS_ADDR", "127.0.0.1:6379"))

	nodeID := resolveNodeID()
	coord := cluster.NewCoordinator(rdb, nodeID)

	ossStore, err := initOSS(rootCtx)
	if err != nil {
		slog.Error("初始化 OSS 失败", "err", err)
		os.Exit(1)
	}
	slog.Info("OSS 初始化完成", "endpoint", envOr("OSS_ENDPOINT", "127.0.0.1:9000"), "bucket", envOr("OSS_BUCKET", "gin-learn-workspaces"))

	cred, err := agent.NewCredential()
	if err != nil {
		slog.Error("加载模型配置失败", "err", err)
		os.Exit(1)
	}

	sandboxMgr := sandbox.NewManager(ossStore, agent.MemorySeed())
	defer func() {
		if err := sandboxMgr.Close(); err != nil {
			slog.Warn("关闭本地沙箱容器失败", "err", err)
		}
	}()

	bus := core.NewEventBus(rdb)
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

	jobQueue, err := queue.NewRabbitMQ(os.Getenv("RABBITMQ_URL"), coord)
	if err != nil {
		slog.Error("初始化 RabbitMQ 失败", "err", err)
		os.Exit(1)
	}
	slog.Info("RabbitMQ 初始化完成", "nodeID", nodeID)
	defer func() {
		if err := jobQueue.Close(); err != nil {
			slog.Warn("关闭 RabbitMQ 连接失败", "err", err)
		}
	}()

	botService := bot.NewBotService(botRepo, ag, bus, jobQueue, sandboxMgr, coord)
	botHandler := bot.NewBotHandler(botService, bus)

	go func() {
		if err := botService.RunJobs(rootCtx); err != nil {
			slog.Error("RabbitMQ 消费者退出", "err", err)
		}
	}()
	coord.SubscribeCancel(rootCtx, jobQueue.Cancel)

	// 节点专属队列声明并启动消费后，再向 Redis 注册存活心跳，避免其他节点过早路由消息进来
	coord.StartHeartbeat(rootCtx)

	// 定时任务：每 30 秒扫一次 bot_tasks，到点的按路由塞进对应节点的队列
	scheduler := bot.NewScheduler(botRepo, botService)
	go scheduler.Run(rootCtx)

	routerDeps := router.Deps{
		User:    userHandler,
		Bot:     botHandler,
		Repo:    botRepo,
		Manager: manager,
	}
	r := router.NewRouter(&routerDeps)

	addr := envOr("HTTP_ADDR", defaultHTTPAddr)
	slog.Info("HTTP 服务监听", "addr", addr, "nodeID", nodeID)
	if err := r.Run(addr); err != nil {
		slog.Error("HTTP 服务启动失败", "addr", addr, "err", err)
		os.Exit(1)
	}
}

func mustEnv(key string) string {
	val := strings.TrimSpace(os.Getenv(key))
	if val == "" {
		slog.Error("缺少环境变量", "config", key)
		os.Exit(1)
	}
	return val
}

func envOr(key, fallback string) string {
	if val := strings.TrimSpace(os.Getenv(key)); val != "" {
		return val
	}
	return fallback
}

func resolveNodeID() string {
	if id := strings.TrimSpace(os.Getenv("NODE_ID")); id != "" {
		return id
	}
	if host, err := os.Hostname(); err == nil && strings.TrimSpace(host) != "" {
		return host
	}
	return "node-1"
}

func initRedis(ctx context.Context) (*redis.Client, error) {
	dbNum := 0
	if raw := strings.TrimSpace(os.Getenv("REDIS_DB")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			slog.Warn("REDIS_DB 不合法，使用默认 DB 0", "value", raw, "err", err)
		} else {
			dbNum = n
		}
	}

	rdb := redis.NewClient(&redis.Options{
		Addr:     envOr("REDIS_ADDR", "127.0.0.1:6379"),
		Password: strings.TrimSpace(os.Getenv("REDIS_PASSWORD")),
		DB:       dbNum,
	})

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := rdb.Ping(pingCtx).Err(); err != nil {
		_ = rdb.Close()
		return nil, err
	}
	return rdb, nil
}

func initOSS(ctx context.Context) (*storage.OSSStore, error) {
	useSSL := false
	if raw := strings.TrimSpace(os.Getenv("OSS_USE_SSL")); raw != "" {
		b, err := strconv.ParseBool(raw)
		if err != nil {
			slog.Warn("OSS_USE_SSL 不合法，默认关闭 SSL", "value", raw, "err", err)
		} else {
			useSSL = b
		}
	}

	initCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return storage.NewOSSStore(initCtx, storage.OSSConfig{
		Endpoint:  envOr("OSS_ENDPOINT", "127.0.0.1:9000"),
		AccessKey: envOr("OSS_ACCESS_KEY", "minioadmin"),
		SecretKey: envOr("OSS_SECRET_KEY", "minioadmin"),
		Bucket:    envOr("OSS_BUCKET", "gin-learn-workspaces"),
		UseSSL:    useSSL,
	})
}
