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
	JobID     int64           `json:"job_id"`
	JobEpoch  int64           `json:"job_epoch"`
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

// BotJob 持久化一条待执行或执行中的 bot 任务。
// 节点宕机或 MQ 唤醒信号丢失后，新节点仍可按 id 顺序从数据库接管并继续执行。
type BotJob struct {
	ID         int64      `gorm:"primaryKey" json:"id"`
	BotID      int64      `json:"bot_id"`
	UserID     int64      `json:"user_id"`
	Source     string     `gorm:"size:16;default:user" json:"source"`
	Content    string     `gorm:"type:mediumtext" json:"content"`
	Status     string     `gorm:"size:16;default:pending" json:"status"`
	OwnerNode  string     `gorm:"size:128;default:''" json:"owner_node"`
	Epoch      int64      `gorm:"default:0" json:"epoch"`
	LeaseUntil *time.Time `json:"lease_until"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

const (
	JobStatusPending  = "pending"
	JobStatusRunning  = "running"
	JobStatusDone     = "done"
	JobStatusFailed   = "failed"
	JobStatusCanceled = "canceled"
)

func (ChatHistory) TableName() string { return "chat_history" }
func (BotContext) TableName() string  { return "bot_context" }
func (BotTask) TableName() string     { return "bot_tasks" }
func (BotJob) TableName() string      { return "bot_jobs" }
func (Bot) TableName() string         { return "bots" }
func (UserMemory) TableName() string  { return "user_memories" }

// UserMemory 持久化用户级长期记忆，按 kind 区分 soul（人格设定）、user（用户画像）、memory（助手笔记），跨会话共享。
type UserMemory struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	UserID    int64     `json:"user_id"`
	Kind      string    `gorm:"size:16" json:"kind"` // soul, user, memory
	Content   string    `gorm:"type:mediumtext" json:"content"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// BotContext 是每个 bot 的上下文状态：一份摘要 + 水位线。
// 它只影响"发给模型什么"，不影响 chat_history 里的完整记录。
type BotContext struct {
	BotID        int64     `gorm:"primaryKey" json:"bot_id"`
	Summary      string    `gorm:"type:mediumtext" json:"summary"`
	FirstKeptID  int64     `json:"first_kept_id"`
	TokensBefore int       `json:"tokens_before"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// chat_history.source 的取值：这条对话是谁开的头
const (
	SourceUser = "user"
	SourceCron = "cron"
)

type ChatRequest struct {
	// bot_id 不再由 body 传入，改走路径参数 /:bot_id/send，middleware 已校验归属
	UserPrompt string `json:"user_prompt"`
}
