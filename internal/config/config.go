package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"gin-learn/internal/agent/browser"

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
	Browser            browser.Config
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

// Load 启动时优先使用工作目录的 .env，避免终端之前导出的旧值覆盖文件中的修改。
func Load() (*Config, error) {
	if err := godotenv.Overload(); err != nil && !errors.Is(err, os.ErrNotExist) {
		var pathErr *os.PathError
		if errors.As(err, &pathErr) {
			return nil, fmt.Errorf("读取 .env 失败: %w", err)
		}
		// 解析器的报错可能包含密钥原文。
		return nil, errors.New(".env 格式错误，请检查变量名、等号和引号")
	}

	var missing []string
	require := func(key string) string {
		v := strings.TrimSpace(os.Getenv(key))
		if v == "" {
			missing = append(missing, key)
		}
		return v
	}

	idle, err := time.ParseDuration(envOr("BROWSER_IDLE_TIMEOUT", "60s"))
	if err != nil {
		return nil, fmt.Errorf("BROWSER_IDLE_TIMEOUT: %w", err)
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
			Bucket:    envOr("OSS_BUCKET", "gin-learn-workspaces"),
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
		Browser: browser.Config{
			Locale:   envOr("BROWSER_LOCALE", ""),
			Timezone: envOr("BROWSER_TIMEZONE", ""),
			Limit:    envInt("BROWSER_LIMIT", 2),
			Idle:     idle,
			Image:    envOr("BROWSER_IMAGE", "gin-browser:dev"),
			Seccomp:  envOr("BROWSER_SECCOMP", "browser-service/seccomp.json"),
		},
		Worker: WorkerConfig{
			Concurrency: envPositiveInt("RUN_CONCURRENCY", 4),
			IdleTimeout: envPositiveDuration("SANDBOX_IDLE_TIMEOUT", 10*time.Minute),
		},
		TavilySearchAPIKey: strings.TrimSpace(os.Getenv("TAVILY_SEARCH_API_KEY")),
		Telegram: TelegramConfig{
			Token:          strings.TrimSpace(os.Getenv("TG_BOT_TOKEN")),
			AllowedChatIDs: envInt64List("TG_ALLOWED_CHAT_IDS"),
			UserID:         envInt64("TG_USER_ID", 0),
			BotID:          envInt64("TG_BOT_ID", 0),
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
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		slog.Warn("环境变量整数格式不合法，使用默认值", "key", key, "value", raw, "default", fallback, "err", err)
		return fallback
	}
	return n
}

func envInt64(key string, fallback int64) int64 {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		slog.Warn("环境变量整数格式不合法，使用默认值", "key", key, "value", raw, "default", fallback, "err", err)
		return fallback
	}
	return n
}

func envInt64List(key string) []int64 {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return nil
	}
	var out []int64
	for part := range strings.SplitSeq(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		n, err := strconv.ParseInt(part, 10, 64)
		if err != nil {
			slog.Warn("环境变量整数列表项不合法，已跳过", "key", key, "item", part, "err", err)
			continue
		}
		out = append(out, n)
	}
	return out
}

func envPositiveInt(key string, fallback int) int {
	n := envInt(key, fallback)
	if n <= 0 {
		slog.Warn("环境变量必须大于零，使用默认值", "key", key, "value", n, "default", fallback)
		return fallback
	}
	return n
}

func envBool(key string, fallback bool) bool {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	b, err := strconv.ParseBool(raw)
	if err != nil {
		slog.Warn("环境变量布尔格式不合法，使用默认值", "key", key, "value", raw, "default", fallback, "err", err)
		return fallback
	}
	return b
}

func envPositiveDuration(key string, fallback time.Duration) time.Duration {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		slog.Warn("环境变量时长格式不合法，使用默认值", "key", key, "value", raw, "default", fallback, "err", err)
		return fallback
	}
	return d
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
