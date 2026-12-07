package bot

import (
	"context"
	"testing"
	"time"
)

type fakeTaskStore struct {
	bot     Bot
	created []BotTask
}

func (f *fakeTaskStore) GetBot(_ context.Context, _ int64) (*Bot, error) {
	b := f.bot
	return &b, nil
}

func (f *fakeTaskStore) CreateTask(_ context.Context, task *BotTask) error {
	f.created = append(f.created, *task)
	return nil
}

func TestAddTaskSchedulesReminders(t *testing.T) {
	at := time.Now().Add(time.Hour).Truncate(time.Second)
	tests := []struct {
		name    string
		args    remindArgs
		delay   time.Duration
		cron    string
		wantErr bool
	}{
		{name: "delay", args: remindArgs{Delay: " 30m ", Prompt: "提醒我喝水"}, delay: 30 * time.Minute},
		{name: "at", args: remindArgs{At: at.Format(time.RFC3339), Prompt: "提醒我喝水"}},
		{name: "cron", args: remindArgs{Cron: " 0 9 * * * ", Prompt: "提醒我喝水"}, cron: "0 9 * * *"},
		{name: "zero delay", args: remindArgs{Delay: "0s", Prompt: "提醒我喝水"}, wantErr: true},
		{name: "negative delay", args: remindArgs{Delay: "-30m", Prompt: "提醒我喝水"}, wantErr: true},
		{name: "invalid delay", args: remindArgs{Delay: "later", Prompt: "提醒我喝水"}, wantErr: true},
		{name: "multiple modes", args: remindArgs{Delay: "30m", At: at.Format(time.RFC3339), Prompt: "提醒我喝水"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeTaskStore{bot: Bot{ID: 7, UserID: 42}}
			before := time.Now()
			_, err := addTask(context.Background(), store, 7, tt.args)
			after := time.Now()
			if tt.wantErr {
				if err == nil {
					t.Fatal("无效提醒应被拒绝")
				}
				if len(store.created) != 0 {
					t.Fatal("无效提醒不应写入任务表")
				}
				return
			}
			if err != nil {
				t.Fatalf("addTask: %v", err)
			}
			if len(store.created) != 1 {
				t.Fatalf("应创建一条任务，实际 %d", len(store.created))
			}
			task := store.created[0]
			if task.BotID != 7 || task.UserID != 42 || task.Prompt != tt.args.Prompt {
				t.Fatalf("任务未保留 bot、用户或提醒内容: %+v", task)
			}
			if !task.Enabled || task.Cron != tt.cron {
				t.Fatalf("任务应启用，且只有周期提醒设置 cron: %+v", task)
			}
			switch {
			case tt.delay > 0:
				if task.NextRunAt.Before(before.Add(tt.delay)) || task.NextRunAt.After(after.Add(tt.delay)) {
					t.Fatalf("延迟提醒应在当前时间加 delay 后触发，实际 %s", task.NextRunAt)
				}
			case tt.cron != "":
				if !task.NextRunAt.After(before) || task.NextRunAt.Hour() != 9 || task.NextRunAt.Minute() != 0 {
					t.Fatalf("周期提醒应安排在下一次九点，实际 %s", task.NextRunAt)
				}
			default:
				if !task.NextRunAt.Equal(at) {
					t.Fatalf("定点提醒时间应为 %s，实际 %s", at, task.NextRunAt)
				}
			}
		})
	}
}
