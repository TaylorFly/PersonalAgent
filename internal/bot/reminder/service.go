package reminder

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"swift/internal/agent/tools"

	"github.com/robfig/cron/v3"
)

const remindDesc = "给用户设一个提醒。用户说“提醒我”“明天九点”“每天早上”“30 分钟后”这类话时调用它。" +
	"指定时间填 at（RFC3339，必须晚于当前时间），重复提醒填 cron，延迟提醒填 delay（例如 30m），三者只能填一个。" +
	"设好后到点会自动跑一轮，把 prompt 当作对话发给你自己，你再回复用户。"

type deleteArgs struct {
	ID int64 `json:"id" jsonschema:"required" jsonschema_description:"要删除的提醒编号（对应 list_reminders 返回的 #id）"`
}

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) List(ctx context.Context, userID, botID int64) ([]Task, error) {
	tasks, err := s.store.List(ctx, userID, botID)
	if err != nil {
		return nil, err
	}
	if tasks == nil {
		return []Task{}, nil
	}
	return tasks, nil
}

func (s *Service) Create(ctx context.Context, userID, botID int64, in CreateArgs) (*Task, error) {
	if botID <= 0 || !s.store.IsOwnedBot(ctx, botID, userID) {
		return nil, ErrBotNotFound
	}
	return createTask(ctx, s.store, botID, in)
}

func (s *Service) Update(ctx context.Context, userID int64, in UpdateArgs) (*Task, error) {
	return updateTask(ctx, s.store, userID, in)
}

func (s *Service) Delete(ctx context.Context, userID, taskID int64) error {
	return deleteTask(ctx, s.store, userID, taskID)
}

// RegisterTools 把定时提醒的完整 CRUD 工具挂到这一轮的 registry 上。
// 工具在宿主侧读写库，不进入沙箱。
func RegisterTools(store Store, userID, botID int64, reg *tools.Registry) {
	reg.Add("remind", remindDesc, func(ctx context.Context, in CreateArgs) (string, error) {
		task, err := createTask(ctx, store, botID, in)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("已设好提醒 #%d，下次触发：%s", task.ID, task.NextRunAt.Format("2006-01-02 15:04")), nil
	}).Add("list_reminders", "列出当前用户的所有定时提醒（含编号、状态、周期或触发时间、内容）。修改或取消提醒前先调用它确认编号。", func(ctx context.Context, _ struct{}) (string, error) {
		uid, err := resolveUserID(ctx, store, userID, botID)
		if err != nil {
			return "", err
		}
		return formatTaskList(ctx, store, uid, botID)
	}).Add("update_reminder", "修改已有定时提醒的内容、触发时间/周期，或暂停（enabled=false）/恢复（enabled=true）。", func(ctx context.Context, in UpdateArgs) (string, error) {
		uid, err := resolveUserID(ctx, store, userID, botID)
		if err != nil {
			return "", err
		}
		task, err := updateTask(ctx, store, uid, in)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("已更新提醒 #%d（%s，下次触发：%s）", task.ID, statusLabel(*task), task.NextRunAt.Format("2006-01-02 15:04")), nil
	}).Add("delete_reminder", "永久删除一条定时提醒。", func(ctx context.Context, in deleteArgs) (string, error) {
		uid, err := resolveUserID(ctx, store, userID, botID)
		if err != nil {
			return "", err
		}
		if err := deleteTask(ctx, store, uid, in.ID); err != nil {
			return "", err
		}
		return fmt.Sprintf("已删除提醒 #%d", in.ID), nil
	})
}

func resolveUserID(ctx context.Context, store Store, userID, botID int64) (int64, error) {
	if userID > 0 {
		return userID, nil
	}
	return store.GetBotUserID(ctx, botID)
}

func createTask(ctx context.Context, store Store, botID int64, in CreateArgs) (*Task, error) {
	prompt := strings.TrimSpace(in.Prompt)
	if prompt == "" {
		return nil, errors.New("prompt 不能为空")
	}
	cronExpr, nextRunAt, provided, err := parseSchedule(in.At, in.Cron, in.Delay)
	if err != nil {
		return nil, err
	}
	if !provided {
		return nil, errors.New("at、cron 和 delay 只能填一个")
	}
	uid, err := store.GetBotUserID(ctx, botID)
	if err != nil {
		return nil, err
	}
	task := Task{
		BotID:     botID,
		UserID:    uid,
		Cron:      cronExpr,
		Prompt:    prompt,
		Enabled:   true,
		NextRunAt: nextRunAt,
	}
	if err := store.Create(ctx, &task); err != nil {
		return nil, err
	}
	slog.Info("定时提醒已创建", "taskID", task.ID, "botID", botID, "userID", uid, "cron", task.Cron, "nextRunAt", task.NextRunAt)
	return &task, nil
}

func updateTask(ctx context.Context, store Store, userID int64, in UpdateArgs) (*Task, error) {
	if in.ID <= 0 {
		return nil, errors.New("id 必须大于 0")
	}
	task, err := store.Get(ctx, userID, in.ID)
	if err != nil {
		return nil, err
	}

	cronExpr, nextRunAt, scheduleChanged, err := parseSchedule(in.At, in.Cron, in.Delay)
	if err != nil {
		return nil, err
	}
	prompt := strings.TrimSpace(in.Prompt)
	if prompt == "" && !scheduleChanged && in.Enabled == nil {
		return nil, errors.New("至少需要提供 prompt、触发时间或 enabled 中的一项")
	}

	if prompt != "" {
		task.Prompt = prompt
	}
	if scheduleChanged {
		task.Cron = cronExpr
		task.NextRunAt = nextRunAt
		if in.Enabled == nil {
			task.Enabled = true
		}
	}
	if in.Enabled != nil {
		task.Enabled = *in.Enabled
	}

	// 恢复启用时确保 next_run_at 有效：周期任务顺延到下一次，一次性过期任务要求重设时间。
	if task.Enabled && !task.NextRunAt.After(time.Now()) {
		if task.Cron != "" {
			spec, err := cron.ParseStandard(task.Cron)
			if err != nil {
				return nil, fmt.Errorf("cron 表达式 %q 不合法", task.Cron)
			}
			task.NextRunAt = spec.Next(time.Now())
		} else {
			return nil, errors.New("该一次性提醒的时间已过，请重新指定新的触发时间")
		}
	}

	found, err := store.Update(ctx, task)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, ErrNotFound
	}
	slog.Info("定时提醒已更新", "taskID", task.ID, "userID", userID, "enabled", task.Enabled, "cron", task.Cron, "nextRunAt", task.NextRunAt)
	return task, nil
}

func deleteTask(ctx context.Context, store Store, userID, taskID int64) error {
	if taskID <= 0 {
		return errors.New("id 必须大于 0")
	}
	found, err := store.Delete(ctx, userID, taskID)
	if err != nil {
		return err
	}
	if !found {
		return ErrNotFound
	}
	slog.Info("定时提醒已删除", "taskID", taskID, "userID", userID)
	return nil
}

func formatTaskList(ctx context.Context, store Store, userID, currentBotID int64) (string, error) {
	tasks, err := store.List(ctx, userID, 0)
	if err != nil {
		return "", err
	}
	if len(tasks) == 0 {
		return "当前没有任何定时提醒。", nil
	}
	var b strings.Builder
	for i, t := range tasks {
		if i > 0 {
			b.WriteByte('\n')
		}
		schedule := "一次性"
		if t.Cron != "" {
			schedule = "周期(" + t.Cron + ")"
		}
		scope := ""
		if currentBotID > 0 && t.BotID != currentBotID {
			scope = fmt.Sprintf(" [对话#%d]", t.BotID)
		}
		fmt.Fprintf(&b, "[#%d] [%s] %s 下次:%s%s | %s",
			t.ID, statusLabel(t), schedule, t.NextRunAt.Format("2006-01-02 15:04"), scope, t.Prompt)
	}
	return b.String(), nil
}

func statusLabel(t Task) string {
	if t.Enabled {
		return "启用"
	}
	if t.Cron == "" && !t.NextRunAt.After(time.Now()) {
		return "已结束"
	}
	return "已暂停"
}

func parseSchedule(atRaw, cronRaw, delayRaw string) (cronExpr string, nextRunAt time.Time, provided bool, err error) {
	at, cronExpr, delayExpr := strings.TrimSpace(atRaw), strings.TrimSpace(cronRaw), strings.TrimSpace(delayRaw)
	modes := 0
	for _, value := range []string{at, cronExpr, delayExpr} {
		if value != "" {
			modes++
		}
	}
	if modes == 0 {
		return "", time.Time{}, false, nil
	}
	if modes > 1 {
		return "", time.Time{}, false, errors.New("at、cron 和 delay 只能填一个")
	}
	switch {
	case at != "":
		when, err := parseWhen(at)
		if err != nil {
			return "", time.Time{}, false, err
		}
		return "", when, true, nil
	case delayExpr != "":
		delay, err := time.ParseDuration(delayExpr)
		if err != nil {
			return "", time.Time{}, false, errors.New("delay 格式不合法，用 30m、2h、10s 这样的时长")
		}
		if delay <= 0 {
			return "", time.Time{}, false, errors.New("delay 必须大于零")
		}
		return "", time.Now().Add(delay), true, nil
	default:
		spec, err := cron.ParseStandard(cronExpr)
		if err != nil {
			return "", time.Time{}, false, fmt.Errorf("cron 表达式 %q 不合法，用五段式，比如 0 9 * * *", cronExpr)
		}
		return cronExpr, spec.Next(time.Now()), true, nil
	}
}

// parseWhen 收几种常见写法，模型不一定每次都吐标准 RFC3339。
func parseWhen(s string) (time.Time, error) {
	layouts := []string{
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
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
