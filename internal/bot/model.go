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
	ID               int64           `gorm:"primaryKey" json:"id"`
	BotID            int64           `json:"bot_id"`
	ClientMsgID      string          `gorm:"size:64" json:"client_msg_id"`
	Role             string          `gorm:"size:16" json:"role"`
	Content          string          `gorm:"type:mediumtext" json:"content"`
	Payload          json.RawMessage `json:"payload"`
	PromptTokens     int             `json:"prompt_tokens"`
	CompletionTokens int             `json:"completion_tokens"`
	CreatedAt        time.Time       `json:"created_at"`
}

type CreateBotRequest struct {
	BotName string `json:"bot_name"`
}

func (ChatHistory) TableName() string { return "chat_history" }
func (Bot) TableName() string         { return "bots" }

type ChatRequest struct {
	BotID      int64  `json:"bot_id"`
	UserPrompt string `json:"user_prompt"`
}
