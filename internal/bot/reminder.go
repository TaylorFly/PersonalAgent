package bot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"gin-learn/internal/agent/tools"

	"github.com/robfig/cron/v3"
)

// remindArgs 支持指定时间、cron 周期和相对延迟，三选一。
type remindArgs struct {
	At     string `json:"at,omitempty" jsonschema_description:"一次性提醒的时间点，RFC3339 格式，例如 2026-11-13T09:00:00+08:00。必须晚于当前时间"`
	Cron   string `json:"cron,omitempty" jsonschema_description:"重复提醒的 cron 表达式（五段式），例如 0 9 * * * 表示每天 9 点"`
	Delay  string `json:"delay,omitempty" jsonschema_description:"延迟多久后提醒一次，使用时长格式，例如 30m 表示 30 分钟后，2h 表示 2 小时后，10s 表示 10 秒后"`
	Prompt string `json:"prompt" jsonschema:"required" jsonschema_description:"到点时对用户说的话，一句话"`
}

const remindDesc = "给用户设一个提醒。用户说“提醒我”“明天九点”“每天早上”“30 分钟后”这类话时调用它。" +
	"指定时间填 at（RFC3339，必须晚于当前时间），重复提醒填 cron，延迟提醒填 delay（例如 30m），三者只能填一个。" +
	"设好后到点会自动跑一轮，把 prompt 当作对话发给你自己，你再回复用户。"

type taskStore interface {
	GetBot(ctx context.Context, botID int64) (*Bot, error)
	CreateTask(ctx context.Context, task *BotTask) error
}

// registerRemind 把 remind 挂到这一轮的 registry 上。
// 工具在宿主侧写库，不进入沙箱。
func registerRemind(store taskStore, botID int64, reg *tools.Registry) {
	reg.Add("remind", remindDesc, func(ctx context.Context, in remindArgs) (string, error) {
		return addTask(ctx, store, botID, in)
	})
}

// addTask 将三种提醒统一落库，由 Scheduler 到期后入队。
func addTask(ctx context.Context, store taskStore, botID int64, in remindArgs) (string, error) {
	at, cronExpr, delayExpr := strings.TrimSpace(in.At), strings.TrimSpace(in.Cron), strings.TrimSpace(in.Delay)
	if strings.TrimSpace(in.Prompt) == "" {
		return "", errors.New("prompt 不能为空")
	}
	modes := 0
	for _, value := range []string{at, cronExpr, delayExpr} {
		if value != "" {
			modes++
		}
	}
	if modes != 1 {
		return "", errors.New("at、cron 和 delay 只能填一个")
	}

	bot, err := store.GetBot(ctx, botID)
	if err != nil {
		return "", err
	}
	task := BotTask{BotID: botID, UserID: bot.UserID, Prompt: in.Prompt, Enabled: true}

	switch {
	case at != "": // 具体的时间
		when, err := parseWhen(at)
		if err != nil {
			return "", err
		}
		task.NextRunAt = when
	case delayExpr != "":
		delay, err := time.ParseDuration(delayExpr)
		if err != nil {
			return "", errors.New("delay 格式不合法，用 30m、2h、10s 这样的时长")
		}
		if delay <= 0 {
			return "", errors.New("delay 必须大于零")
		}
		task.NextRunAt = time.Now().Add(delay) // cron 留空，和 at 一样只执行一次。
	default:
		spec, err := cron.ParseStandard(cronExpr)
		if err != nil {
			return "", fmt.Errorf("cron 表达式 %q 不合法，用五段式，比如 0 9 * * *", cronExpr)
		}
		// cron是表达式，NextRunAt是根据表达式计算出下一次运行的时间
		task.Cron = cronExpr
		task.NextRunAt = spec.Next(time.Now())
	}

	if err := store.CreateTask(ctx, &task); err != nil {
		return "", err
	}
	slog.Info("定时提醒已创建", "taskID", task.ID, "botID", botID, "userID", bot.UserID, "cron", task.Cron, "nextRunAt", task.NextRunAt)
	return "已设好，下次触发：" + task.NextRunAt.Format("2006-01-02 15:04"), nil
}

// parseWhen 收几种常见写法，模型不一定每次都吐标准 RFC3339。
func parseWhen(s string) (time.Time, error) {
	layouts := []string{
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
	}
	for _, layout := range layouts {
		t, err := time.ParseInLocation(layout, s, time.Local)
		if err != nil {
			continue
		}
		if !t.After(time.Now()) {
			return time.Time{}, fmt.Errorf("%s 已经过去了，要设将来的时间", s)
		}
		return t, nil
	}
	return time.Time{}, fmt.Errorf("时间格式看不懂：%s，用 2026-11-13T09:00:00+08:00 这种", s)
}
