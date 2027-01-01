package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	HTTPAddr    string
	NodeID      string
	DatabaseURL string
	JWTSecret   string

	Redis              RedisConfig
	OSS                OSSConfig
	OpenAI             OpenAIConfig
	Sandbox            SandboxConfig
	Worker             WorkerConfig
	TavilySearchAPIKey string
	Telegram           TelegramConfig
}

type TelegramConfig struct {
	Token          string
	AllowedChatIDs []int64
	UserID         int64
	BotID          int64
}

type RedisConfig struct {
	Addr     string
	Password string
	DB       int
}

type OSSConfig struct {
	Endpoint  string
	AccessKey string
	SecretKey string
	Bucket    string
	UseSSL    bool
}

type OpenAIConfig struct {
	BaseURL string
	APIKey  string
	Model   string
}

type SandboxConfig struct {
	Image     string
	Dir       string
	Runtime   string
	Memory    string
	CPUs      string
	PidsLimit int
}

type WorkerConfig struct {
	Concurrency int
	IdleTimeout time.Duration
}

// Load 加载环境变量；工作目录存在 .env 时补齐未设置的项（已有进程环境变量优先）。
func Load() (*Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("读取或解析 .env 失败，请检查文件权限与格式")
	}

	var missing []string
	require := func(key string) string {
		v := strings.TrimSpace(os.Getenv(key))
		if v == "" {
			missing = append(missing, key)
		}
		return v
	}

	cfg := &Config{
		HTTPAddr:    envOr("HTTP_ADDR", ":8080"),
		NodeID:      resolveNodeID(),
		DatabaseURL: require("DATABASE_URL"),
		JWTSecret:   require("JWT_SECRET"),

		Redis: RedisConfig{
			Addr:     envOr("REDIS_ADDR", "127.0.0.1:6379"),
			Password: strings.TrimSpace(os.Getenv("REDIS_PASSWORD")),
			DB:       envInt("REDIS_DB", 0),
		},
		OSS: OSSConfig{
			Endpoint:  envOr("OSS_ENDPOINT", "127.0.0.1:9000"),
			AccessKey: envOr("OSS_ACCESS_KEY", "minioadmin"),
			SecretKey: envOr("OSS_SECRET_KEY", "minioadmin"),
			Bucket:    envOr("OSS_BUCKET", "swift-workspaces"),
			UseSSL:    envBool("OSS_USE_SSL", false),
		},
		OpenAI: OpenAIConfig{
			Model:   require("OPENAI_MODEL"),
			BaseURL: require("OPENAI_BASE_URL"),
			APIKey:  require("OPENAI_API_KEY"),
		},
		Sandbox: SandboxConfig{
			Image:     envOr("SANDBOX_IMAGE", "agent-sandbox:dev"),
			Dir:       envOr("SANDBOX_DIR", "data/sandboxes"),
			Runtime:   strings.TrimSpace(os.Getenv("SANDBOX_RUNTIME")),
			Memory:    envOr("SANDBOX_MEMORY", "512m"),
			CPUs:      envOr("SANDBOX_CPUS", "1"),
			PidsLimit: envPositiveInt("SANDBOX_PIDS_LIMIT", 256),
		},
		Worker: WorkerConfig{
			Concurrency: envPositiveInt("RUN_CONCURRENCY", 4),
			IdleTimeout: envPositiveDuration("SANDBOX_IDLE_TIMEOUT", 10*time.Minute),
		},
		TavilySearchAPIKey: strings.TrimSpace(os.Getenv("TAVILY_SEARCH_API_KEY")),
		Telegram: TelegramConfig{
			Token:          strings.TrimSpace(os.Getenv("TG_BOT_TOKEN")),
			AllowedChatIDs: envInt64List("TG_ALLOWED_CHAT_IDS"),
			UserID:         int64(envInt("TG_USER_ID", 0)),
			BotID:          int64(envInt("TG_BOT_ID", 0)),
		},
	}

	if len(missing) > 0 {
		return nil, fmt.Errorf("缺少必要环境变量: %s", strings.Join(missing, ", "))
	}
	return cfg, nil
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(key))); err == nil {
		return n
	}
	return fallback
}

func envPositiveInt(key string, fallback int) int {
	if n := envInt(key, fallback); n > 0 {
		return n
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	if b, err := strconv.ParseBool(strings.TrimSpace(os.Getenv(key))); err == nil {
		return b
	}
	return fallback
}

func envPositiveDuration(key string, fallback time.Duration) time.Duration {
	if d, err := time.ParseDuration(strings.TrimSpace(os.Getenv(key))); err == nil && d > 0 {
		return d
	}
	return fallback
}

func envInt64List(key string) []int64 {
	var out []int64
	for part := range strings.SplitSeq(os.Getenv(key), ",") {
		if n, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64); err == nil {
			out = append(out, n)
		}
	}
	return out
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
