// Package memory 管理用户级长期记忆（user_memories 表：soul / user / memory），跨会话共享。
package memory

import (
	"errors"
	"time"
)

var ErrNotFound = errors.New("无法找到记忆")

// Entry 持久化一条用户级长期记忆，按 kind 区分 soul（人格设定）、user（用户画像）、memory（助手笔记）。
type Entry struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	UserID    int64     `json:"user_id"`
	Kind      string    `gorm:"size:16" json:"kind"` // soul, user, memory
	Content   string    `gorm:"type:mediumtext" json:"content"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Entry) TableName() string { return "user_memories" }

// ListResponse 返回前端展示和编辑用户级长期记忆所需的全部状态。
type ListResponse struct {
	Soul         string  `json:"soul"`
	DefaultSoul  string  `json:"default_soul"`
	IsCustomSoul bool    `json:"is_custom_soul"`
	Items        []Entry `json:"items"`
}
