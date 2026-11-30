package bot

import (
	"context"
	"testing"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestAddTaskSchedulesRemindersInDatabase(t *testing.T) {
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
			svc, created := reminderTestService(t)
			before := time.Now()
			_, err := svc.addTask(context.Background(), 7, tt.args)
			after := time.Now()
			if tt.wantErr {
				if err == nil {
					t.Fatal("无效提醒应被拒绝")
				}
				if len(*created) != 0 {
					t.Fatal("无效提醒不应写入任务表")
				}
				return
			}
			if err != nil {
				t.Fatalf("addTask: %v", err)
			}
			if len(*created) != 1 {
				t.Fatalf("应创建一条任务，实际 %d", len(*created))
			}
			task := (*created)[0]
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

// DryRun 捕获实际创建的任务；queue 留空，确保三种提醒都不依赖 MQ 来创建。
func reminderTestService(t *testing.T) (*BotService, *[]BotTask) {
	t.Helper()
	db, err := gorm.Open(mysql.New(mysql.Config{SkipInitializeWithVersion: true}), &gorm.Config{
		DryRun:                 true,
		DisableAutomaticPing:   true,
		SkipDefaultTransaction: true,
	})
	if err != nil {
		t.Fatalf("gorm.Open: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("db.DB: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.Callback().Query().After("gorm:query").Register("test:load_bot", func(tx *gorm.DB) {
		if bot, ok := tx.Statement.Dest.(*Bot); ok {
			*bot = Bot{ID: 7, UserID: 42}
		}
	}); err != nil {
		t.Fatalf("注册查询回调: %v", err)
	}
	var created []BotTask
	if err := db.Callback().Create().After("gorm:create").Register("test:capture_task", func(tx *gorm.DB) {
		if task, ok := tx.Statement.Dest.(*BotTask); ok {
			created = append(created, *task)
		}
	}); err != nil {
		t.Fatalf("注册创建回调: %v", err)
	}
	return &BotService{repo: NewBotRepository(db)}, &created
}
