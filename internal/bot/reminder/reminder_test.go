package reminder

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"swift/internal/agent/tools"

	"github.com/gin-gonic/gin"
)

type fakeStore struct {
	bots    map[int64]int64 // botID -> userID
	created []Task
	nextID  int64
}

func (f *fakeStore) GetBotUserID(_ context.Context, botID int64) (int64, error) {
	if uid, ok := f.bots[botID]; ok {
		return uid, nil
	}
	return 0, ErrBotNotFound
}

func (f *fakeStore) IsOwnedBot(_ context.Context, botID, userID int64) bool {
	return f.bots[botID] == userID
}

func (f *fakeStore) Create(_ context.Context, task *Task) error {
	f.nextID++
	task.ID = f.nextID
	f.created = append(f.created, *task)
	return nil
}

func (f *fakeStore) List(_ context.Context, userID, botID int64) ([]Task, error) {
	var out []Task
	for _, t := range f.created {
		if t.UserID != userID || (botID > 0 && t.BotID != botID) {
			continue
		}
		out = append(out, t)
	}
	return out, nil
}

func (f *fakeStore) Get(_ context.Context, userID, taskID int64) (*Task, error) {
	for _, t := range f.created {
		if t.ID == taskID && t.UserID == userID {
			cp := t
			return &cp, nil
		}
	}
	return nil, ErrNotFound
}

func (f *fakeStore) Update(_ context.Context, task *Task) (bool, error) {
	for i := range f.created {
		if f.created[i].ID == task.ID && f.created[i].UserID == task.UserID {
			f.created[i].Prompt = task.Prompt
			f.created[i].Cron = task.Cron
			f.created[i].Enabled = task.Enabled
			f.created[i].NextRunAt = task.NextRunAt
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeStore) Delete(_ context.Context, userID, taskID int64) (bool, error) {
	for i := range f.created {
		if f.created[i].ID == taskID && f.created[i].UserID == userID {
			f.created = append(f.created[:i], f.created[i+1:]...)
			return true, nil
		}
	}
	return false, nil
}

func TestCreateTaskSchedulesReminders(t *testing.T) {
	at := time.Now().Add(time.Hour).Truncate(time.Second)
	tests := []struct {
		name    string
		args    CreateArgs
		delay   time.Duration
		cron    string
		wantErr bool
	}{
		{name: "delay", args: CreateArgs{Delay: " 30m ", Prompt: "提醒我喝水"}, delay: 30 * time.Minute},
		{name: "at", args: CreateArgs{At: at.Format(time.RFC3339), Prompt: "提醒我喝水"}},
		{name: "cron", args: CreateArgs{Cron: " 0 9 * * * ", Prompt: "提醒我喝水"}, cron: "0 9 * * *"},
		{name: "zero delay", args: CreateArgs{Delay: "0s", Prompt: "提醒我喝水"}, wantErr: true},
		{name: "negative delay", args: CreateArgs{Delay: "-30m", Prompt: "提醒我喝水"}, wantErr: true},
		{name: "invalid delay", args: CreateArgs{Delay: "later", Prompt: "提醒我喝水"}, wantErr: true},
		{name: "multiple modes", args: CreateArgs{Delay: "30m", At: at.Format(time.RFC3339), Prompt: "提醒我喝水"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{bots: map[int64]int64{7: 42}}
			before := time.Now()
			_, err := createTask(context.Background(), store, 7, tt.args)
			after := time.Now()
			if tt.wantErr {
				if err == nil || len(store.created) != 0 {
					t.Fatalf("无效提醒应被拒绝且不落库: err=%v count=%d", err, len(store.created))
				}
				return
			}
			if err != nil {
				t.Fatalf("createTask: %v", err)
			}
			task := store.created[0]
			if task.BotID != 7 || task.UserID != 42 || task.Prompt != tt.args.Prompt || !task.Enabled || task.Cron != tt.cron {
				t.Fatalf("任务字段不符: %+v", task)
			}
			switch {
			case tt.delay > 0:
				if task.NextRunAt.Before(before.Add(tt.delay)) || task.NextRunAt.After(after.Add(tt.delay)) {
					t.Fatalf("延迟提醒时间不符: %s", task.NextRunAt)
				}
			case tt.cron != "":
				if !task.NextRunAt.After(before) || task.NextRunAt.Hour() != 9 || task.NextRunAt.Minute() != 0 {
					t.Fatalf("周期提醒时间不符: %s", task.NextRunAt)
				}
			default:
				if !task.NextRunAt.Equal(at) {
					t.Fatalf("定点提醒时间应为 %s，实际 %s", at, task.NextRunAt)
				}
			}
		})
	}
}

func TestReminderCRUDToolsAndHTTPCrud(t *testing.T) {
	ctx := context.Background()
	store := &fakeStore{bots: map[int64]int64{7: 42, 8: 99}}
	reg := tools.NewRegistry()
	RegisterTools(store, 42, 7, reg)

	out, err := reg.Run(ctx, "remind", json.RawMessage(`{"cron":"0 9 * * *","prompt":"喝水"}`))
	if err != nil || !strings.Contains(out.Text, "#1") {
		t.Fatalf("remind 失败: out=%q err=%v", out.Text, err)
	}
	out, err = reg.Run(ctx, "list_reminders", json.RawMessage(`{}`))
	if err != nil || !strings.Contains(out.Text, "[#1]") || !strings.Contains(out.Text, "喝水") {
		t.Fatalf("list_reminders 失败: out=%q err=%v", out.Text, err)
	}

	out, err = reg.Run(ctx, "update_reminder", json.RawMessage(`{"id":1,"enabled":false,"prompt":"喝温水"}`))
	if err != nil || !strings.Contains(out.Text, "已暂停") {
		t.Fatalf("暂停提醒失败: out=%q err=%v", out.Text, err)
	}
	store.created[0].NextRunAt = time.Now().Add(-2 * time.Hour)
	out, err = reg.Run(ctx, "update_reminder", json.RawMessage(`{"id":1,"enabled":true}`))
	if err != nil || !store.created[0].Enabled || !store.created[0].NextRunAt.After(time.Now()) {
		t.Fatalf("恢复过期周期提醒应自动推进下次触发时间: out=%q task=%+v err=%v", out.Text, store.created[0], err)
	}

	store.created = append(store.created, Task{ID: 99, BotID: 7, UserID: 42, Prompt: "过期", Enabled: false, NextRunAt: time.Now().Add(-time.Hour)})
	if _, err := reg.Run(ctx, "update_reminder", json.RawMessage(`{"id":99,"enabled":true}`)); err == nil {
		t.Fatal("已过期的一次性提醒不应允许直接启用")
	}

	otherReg := tools.NewRegistry()
	RegisterTools(store, 99, 8, otherReg)
	if _, err := otherReg.Run(ctx, "update_reminder", json.RawMessage(`{"id":1,"prompt":"越权"}`)); err == nil {
		t.Fatal("跨用户修改提醒应被拒绝")
	}
	if _, err := otherReg.Run(ctx, "delete_reminder", json.RawMessage(`{"id":1}`)); err == nil {
		t.Fatal("跨用户删除提醒应被拒绝")
	}

	if out, err = reg.Run(ctx, "delete_reminder", json.RawMessage(`{"id":1}`)); err != nil || !strings.Contains(out.Text, "#1") {
		t.Fatalf("delete_reminder 失败: out=%q err=%v", out.Text, err)
	}

	// HTTP CRUD
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("X-User-ID", int64(42)); c.Next() })
	h := NewHandler(NewService(store))
	r.GET("/api/tasks", h.List)
	r.POST("/api/tasks", h.Create)
	r.PUT("/api/tasks/:task_id", h.Update)
	r.DELETE("/api/tasks/:task_id", h.Delete)

	do := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	if rec := do(http.MethodPost, "/api/tasks", `{"bot_id":8,"delay":"10m","prompt":"越权"}`); rec.Code != 404 {
		t.Fatalf("非本人 bot 创建任务应返回 404，实际 %d", rec.Code)
	}
	if rec := do(http.MethodPost, "/api/tasks", `{"bot_id":7,"cron":"0 9 * * *","prompt":"早安"}`); rec.Code != 200 {
		t.Fatalf("创建任务失败: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodGet, "/api/tasks", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "早安") {
		t.Fatalf("列出任务失败: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodPut, "/api/tasks/2", `{"enabled":false,"prompt":"改"}`); rec.Code != 200 {
		t.Fatalf("更新任务失败: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodDelete, "/api/tasks/2", ""); rec.Code != 200 {
		t.Fatalf("删除任务失败: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodDelete, "/api/tasks/2", ""); rec.Code != 404 {
		t.Fatalf("重复删除应返回 404，实际 %d", rec.Code)
	}
}
