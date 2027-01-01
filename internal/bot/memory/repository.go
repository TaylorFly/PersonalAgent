package memory

import (
	"context"
	"errors"

	"swift/internal/agent"

	"gorm.io/gorm"
)

type Store interface {
	UpsertSoul(ctx context.Context, userID int64, content string) error
	DeleteSoul(ctx context.Context, userID int64) error
	List(ctx context.Context, userID int64) ([]Entry, error)
	Create(ctx context.Context, mem *Entry) error
	Update(ctx context.Context, userID, id int64, content string) (bool, error)
	Delete(ctx context.Context, userID, id int64) (bool, error)
}

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// UpsertSoul 在 user_memories 中写入或更新用户的唯一 soul 记录。
func (r *Repository) UpsertSoul(ctx context.Context, userID int64, content string) error {
	var existing Entry
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND kind = ?", userID, agent.MemoryKindSoul).
		Take(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return r.db.WithContext(ctx).Create(&Entry{
			UserID:  userID,
			Kind:    agent.MemoryKindSoul,
			Content: content,
		}).Error
	}
	if err != nil {
		return err
	}
	if existing.Content == content {
		return nil
	}
	return r.db.WithContext(ctx).
		Model(&Entry{}).
		Where("id = ?", existing.ID).
		Update("content", content).Error
}

// DeleteSoul 删除用户自定义的 soul 记录，回退到默认 SOUL。
func (r *Repository) DeleteSoul(ctx context.Context, userID int64) error {
	return r.db.WithContext(ctx).
		Where("user_id = ? AND kind = ?", userID, agent.MemoryKindSoul).
		Delete(&Entry{}).Error
}

// List 按 id 正序返回用户的所有长期记忆记录（含 soul、user、memory 三类）。
func (r *Repository) List(ctx context.Context, userID int64) ([]Entry, error) {
	var rows []Entry
	err := r.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("id asc").
		Find(&rows).Error
	return rows, err
}

func (r *Repository) Create(ctx context.Context, mem *Entry) error {
	return r.db.WithContext(ctx).Create(mem).Error
}

// Update 更新归属于 userID 的指定条目（仅限 user / memory）；不存在或不属于该用户返回 (false, nil)。
func (r *Repository) Update(ctx context.Context, userID, id int64, content string) (bool, error) {
	var existing Entry
	err := r.db.WithContext(ctx).
		Where("id = ? AND user_id = ? AND kind IN ?", id, userID, []string{agent.MemoryKindUser, agent.MemoryKindMemory}).
		Take(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if existing.Content == content {
		return true, nil
	}
	res := r.db.WithContext(ctx).
		Model(&Entry{}).
		Where("id = ? AND user_id = ? AND kind IN ?", id, userID, []string{agent.MemoryKindUser, agent.MemoryKindMemory}).
		Update("content", content)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

// Delete 删除归属于 userID 的指定条目（仅限 user / memory）；不存在或不属于该用户返回 (false, nil)。
func (r *Repository) Delete(ctx context.Context, userID, id int64) (bool, error) {
	res := r.db.WithContext(ctx).
		Where("id = ? AND user_id = ? AND kind IN ?", id, userID, []string{agent.MemoryKindUser, agent.MemoryKindMemory}).
		Delete(&Entry{})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}
