// Package reminder 管理定时提醒（bot_tasks 表）、到期调度与 Agent 提醒工具。
package reminder

import (
	"errors"
	"time"
)

var (
	ErrNotFound    = errors.New("无法找到定时任务")
	ErrBotNotFound = errors.New("无法找到Bot")
)

// Task 是一条定时任务：到点往 bot 的队列里塞一个 job。
// next_run_at 落库而不是只在内存里排，进程重启后照样知道谁该跑。
type Task struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	BotID     int64     `json:"bot_id"`
	UserID    int64     `json:"user_id"`
	Cron      string    `gorm:"size:64" json:"cron"`
	Prompt    string    `gorm:"type:text" json:"prompt"`
	Enabled   bool      `json:"enabled"`
	NextRunAt time.Time `json:"next_run_at"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Task) TableName() string { return "bot_tasks" }

// CreateArgs 支持指定时间、cron 周期和相对延迟，三选一。
type CreateArgs struct {
	At     string `json:"at,omitempty" jsonschema_description:"一次性提醒的时间点，RFC3339 格式，例如 2026-11-13T09:00:00+08:00。必须晚于当前时间"`
	Cron   string `json:"cron,omitempty" jsonschema_description:"重复提醒的 cron 表达式（五段式），例如 0 9 * * * 表示每天 9 点"`
	Delay  string `json:"delay,omitempty" jsonschema_description:"延迟多久后提醒一次，使用时长格式，例如 30m 表示 30 分钟后，2h 表示 2 小时后，10s 表示 10 秒后"`
	Prompt string `json:"prompt" jsonschema:"required" jsonschema_description:"到点时对用户说的话，一句话"`
}

type UpdateArgs struct {
	ID      int64  `json:"id" jsonschema:"required" jsonschema_description:"要修改的提醒编号（对应 list_reminders 返回的 #id）"`
	Prompt  string `json:"prompt,omitempty" jsonschema_description:"新的提醒内容，不改可留空"`
	At      string `json:"at,omitempty" jsonschema_description:"新的一次性触发时间（RFC3339，须晚于当前时间）；与 cron/delay 三选一"`
	Cron    string `json:"cron,omitempty" jsonschema_description:"新的周期 cron 表达式（五段式）；与 at/delay 三选一"`
	Delay   string `json:"delay,omitempty" jsonschema_description:"新的延迟时长（如 30m、2h）；与 at/cron 三选一"`
	Enabled *bool  `json:"enabled,omitempty" jsonschema_description:"是否启用：false 暂停，true 恢复"`
}
