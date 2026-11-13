package bot

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gin-learn/internal/agent/tools"

	"github.com/robfig/cron/v3"
)

// remindArgs 是 agent 自己设提醒时填的参数：一次性给 at，重复给 cron。
// At是具体的时间点，用来做一次性的提醒
// Cron是多次，比如每天九点
type remindArgs struct {
	At     string `json:"at,omitempty" jsonschema_description:"一次性提醒的时间点，RFC3339 格式，例如 2026-11-13T09:00:00+08:00。必须晚于当前时间"`
	Cron   string `json:"cron,omitempty" jsonschema_description:"重复提醒的 cron 表达式（五段式），例如 0 9 * * * 表示每天 9 点"`
	Prompt string `json:"prompt" jsonschema:"required" jsonschema_description:"到点时对用户说的话，一句话"`
}

const remindDesc = "给用户设一个提醒。用户说“提醒我”“明天九点”“每天早上”这类话时调用它。" +
	"一次性提醒填 at（RFC3339，必须晚于当前时间），重复提醒填 cron，两个只能填一个。" +
	"设好后到点会自动跑一轮，把 prompt 当作对话发给你自己，你再回复用户。"

// RegisterRemind 把 remind 挂到这一轮的 registry 上。
// 工具是宿主侧的（只写库、不进沙箱），所以在这里注册而不是 tools 包里。
func (sv *BotService) RegisterRemind(botID int64, reg *tools.Registry) {
	reg.Add("remind", remindDesc, func(ctx context.Context, in remindArgs) (string, error) {
		return sv.addTask(ctx, botID, in)
	})
}

// 添加定时任务到db中，scheduler中的tick会定时扫描db中的任务消费
func (sv *BotService) addTask(ctx context.Context, botID int64, in remindArgs) (string, error) {
	// 参数解析，两种时间不能全部为空或者全不为空，prompt不能为空
	at, cronExpr := strings.TrimSpace(in.At), strings.TrimSpace(in.Cron)
	if strings.TrimSpace(in.Prompt) == "" {
		return "", errors.New("prompt 不能为空")
	}
	if (at == "") == (cronExpr == "") {
		return "", errors.New("at 和 cron 只能填一个")
	}

	bot, err := sv.repo.GetBot(ctx, botID)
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
	default:
		spec, err := cron.ParseStandard(cronExpr)
		if err != nil {
			return "", fmt.Errorf("cron 表达式 %q 不合法，用五段式，比如 0 9 * * *", cronExpr)
		}
		// cron是表达式，NextRunAt是根据表达式计算出下一次运行的时间
		task.Cron = cronExpr
		task.NextRunAt = spec.Next(time.Now())
	}

	if err := sv.repo.CreateTask(ctx, &task); err != nil {
		return "", err
	}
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
