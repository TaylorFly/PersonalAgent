// Package bot 管理机器人（bots 表）及其对话历史（chat_history 表）。
//
// Bot 归属某个用户，删除用户时级联删除；ChatHistory 只追加不修改，
// 一条消息一行，content 存人可读的文本，payload 存 provider 特有的结构化附件
// （tool_calls、tool_call_id 等），丢了它下一轮请求会被模型 API 拒绝。
package bot

import (
	"encoding/json"
	"time"
)

type Bot struct {
	ID           int64     `gorm:"primaryKey" json:"id"`
	UserID       int64     `json:"user_id"`
	Name         string    `gorm:"size:64" json:"name"`
	SystemPrompt string    `gorm:"type:mediumtext" json:"system_prompt"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type ChatHistory struct {
	ID        int64           `gorm:"primaryKey" json:"id"`
	BotID     int64           `json:"bot_id"`
	Role      string          `gorm:"size:16" json:"role"`                // system, user, assistant, tool
	Source    string          `gorm:"size:16;default:user" json:"source"` // user, cron
	Content   string          `gorm:"type:mediumtext" json:"content"`
	Payload   json.RawMessage `json:"payload"`
	CreatedAt time.Time       `json:"created_at"`
}

// BotTask 是一条定时任务：到点往 bot 的队列里塞一个 job。
// next_run_at 落库而不是只在内存里排，进程重启后照样知道谁该跑。
type BotTask struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	BotID     int64     `json:"bot_id"`
	UserID    int64     `json:"user_id"`
	Cron      string    `gorm:"size:64" json:"cron"` // Cron是一个表达式
	Prompt    string    `gorm:"type:text" json:"prompt"`
	Enabled   bool      `json:"enabled"`     // 这个任务还有没有下一次
	NextRunAt time.Time `json:"next_run_at"` // 计算出来的下次运行的时间
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type CreateBotRequest struct {
	BotName string `json:"bot_name"`
}

// chat_history.role 的取值，和 DDL 里的 ck_chat_history_role 约束一一对应。
const (
	RoleSystem    = "system"
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleTool      = "tool"
)

func (ChatHistory) TableName() string { return "chat_history" }
func (BotTask) TableName() string     { return "bot_tasks" }
func (Bot) TableName() string         { return "bots" }

// chat_history.source 的取值：这条对话是谁开的头
const (
	SourceUser = "user"
	SourceCron = "cron"
)

type ChatRequest struct {
	BotID      int64  `json:"bot_id"`
	UserPrompt string `json:"user_prompt"`
}
