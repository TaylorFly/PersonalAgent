package bot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"unicode/utf8"

	"gin-learn/internal/agent"
	"gin-learn/internal/agent/tools"
)

const (
	maxMemoryEntryRunes     = 2000
	maxSoulRunes            = 4000
	maxMemoryEntriesPerKind = 200
)

type memoryStore interface {
	UpsertUserSoul(ctx context.Context, userID int64, content string) error
	ListUserMemories(ctx context.Context, userID int64) ([]UserMemory, error)
	CreateUserMemory(ctx context.Context, mem *UserMemory) error
	UpdateUserMemory(ctx context.Context, userID, id int64, content string) (bool, error)
	DeleteUserMemory(ctx context.Context, userID, id int64) (bool, error)
}

type addMemoryArgs struct {
	Kind    string `json:"kind" jsonschema:"required,enum=user,enum=memory" jsonschema_description:"记忆分类：user 表示用户画像（身份、角色、偏好、沟通风格、长期目标）；memory 表示助手笔记（环境与生活事实、长期约定、做过哪些事、经验教训）"`
	Content string `json:"content" jsonschema:"required" jsonschema_description:"单条长期记忆的陈述句内容，不含 markdown 列表符号"`
}

type updateMemoryArgs struct {
	ID      int64  `json:"id" jsonschema:"required" jsonschema_description:"要修改的记忆编号（对应 [#id] 中的数字）"`
	Content string `json:"content" jsonschema:"required" jsonschema_description:"修改后的完整陈述句内容"`
}

type deleteMemoryArgs struct {
	ID int64 `json:"id" jsonschema:"required" jsonschema_description:"要删除的过时或错误记忆编号（对应 [#id] 中的数字）"`
}

type updateSoulArgs struct {
	Content string `json:"content" jsonschema:"required" jsonschema_description:"更新后的完整人格设定（SOUL），仅在用户明确要求改变性格或沟通风格时调用"`
}

// loadMemorySnapshot 从单表 user_memories 一次加载用户级长期记忆快照；读取失败时降级为默认 SOUL 与空列表。
func loadMemorySnapshot(ctx context.Context, store memoryStore, userID int64) agent.MemorySnapshot {
	snap := agent.MemorySnapshot{Soul: agent.DefaultSoul}
	if store == nil || userID <= 0 {
		return snap
	}

	rows, err := store.ListUserMemories(ctx, userID)
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("读取用户长期记忆失败，降级为默认设定", "userID", userID, "err", err)
		}
		return snap
	}
	for _, row := range rows {
		switch row.Kind {
		case agent.MemoryKindSoul:
			if soul := strings.TrimSpace(row.Content); soul != "" {
				snap.Soul = soul
			}
		case agent.MemoryKindUser:
			snap.User = append(snap.User, agent.MemoryEntry{ID: row.ID, Kind: row.Kind, Content: row.Content})
		case agent.MemoryKindMemory:
			snap.Memory = append(snap.Memory, agent.MemoryEntry{ID: row.ID, Kind: row.Kind, Content: row.Content})
		}
	}
	return snap
}

// newMemoryRegistry 构建仅供 RefineMemory 使用的宿主侧记忆工具集。
// 所有写入严格绑定 userID，不暴露给正常对话，也不经过沙箱容器。
func newMemoryRegistry(store memoryStore, userID int64) *tools.Registry {
	return tools.NewRegistry().
		Add("add_memory", "新增一条用户级长期记忆（跨会话共享）。先对照已有 [#id] 条目，避免重复添加。", func(ctx context.Context, in addMemoryArgs) (string, error) {
			return addMemory(ctx, store, userID, in)
		}).
		Add("update_memory", "按 [#id] 更新一条已有的长期记忆。", func(ctx context.Context, in updateMemoryArgs) (string, error) {
			return updateMemory(ctx, store, userID, in)
		}).
		Add("delete_memory", "按 [#id] 删除一条已过时、失效或错误的长期记忆。", func(ctx context.Context, in deleteMemoryArgs) (string, error) {
			return deleteMemory(ctx, store, userID, in)
		}).
		Add("update_soul", "更新用户级 SOUL 人格设定。除非用户明确要求改变性格或说话风格，否则不要调用。", func(ctx context.Context, in updateSoulArgs) (string, error) {
			return updateSoul(ctx, store, userID, in)
		})
}

func addMemory(ctx context.Context, store memoryStore, userID int64, in addMemoryArgs) (string, error) {
	if store == nil || userID <= 0 {
		return "", errors.New("记忆存储不可用")
	}
	kind := strings.TrimSpace(in.Kind)
	if kind != agent.MemoryKindUser && kind != agent.MemoryKindMemory {
		return "", fmt.Errorf("kind 只支持 %q 或 %q", agent.MemoryKindUser, agent.MemoryKindMemory)
	}
	content, err := validateMemoryContent(in.Content, maxMemoryEntryRunes)
	if err != nil {
		return "", err
	}

	existing, err := store.ListUserMemories(ctx, userID)
	if err != nil {
		return "", err
	}
	count := 0
	for _, row := range existing {
		if row.Kind != kind {
			continue
		}
		count++
		if strings.TrimSpace(row.Content) == content {
			return fmt.Sprintf("已存在相同记忆 #%d，无需重复新增", row.ID), nil
		}
	}
	if count >= maxMemoryEntriesPerKind {
		return "", fmt.Errorf("%s 记忆条目已达 %d 条上限，请先用 update_memory 合并或 delete_memory 清理过时条目", kind, maxMemoryEntriesPerKind)
	}

	mem := UserMemory{UserID: userID, Kind: kind, Content: content}
	if err := store.CreateUserMemory(ctx, &mem); err != nil {
		return "", err
	}
	slog.Info("新增用户长期记忆", "userID", userID, "memoryID", mem.ID, "kind", kind)
	return fmt.Sprintf("已新增 %s 记忆 #%d", kind, mem.ID), nil
}

func updateMemory(ctx context.Context, store memoryStore, userID int64, in updateMemoryArgs) (string, error) {
	if store == nil || userID <= 0 {
		return "", errors.New("记忆存储不可用")
	}
	if in.ID <= 0 {
		return "", errors.New("id 必须大于 0")
	}
	content, err := validateMemoryContent(in.Content, maxMemoryEntryRunes)
	if err != nil {
		return "", err
	}

	found, err := store.UpdateUserMemory(ctx, userID, in.ID, content)
	if err != nil {
		return "", err
	}
	if !found {
		return "", fmt.Errorf("记忆 #%d 不存在，请核对已有条目中的编号", in.ID)
	}
	slog.Info("更新用户长期记忆", "userID", userID, "memoryID", in.ID)
	return fmt.Sprintf("已更新记忆 #%d", in.ID), nil
}

func deleteMemory(ctx context.Context, store memoryStore, userID int64, in deleteMemoryArgs) (string, error) {
	if store == nil || userID <= 0 {
		return "", errors.New("记忆存储不可用")
	}
	if in.ID <= 0 {
		return "", errors.New("id 必须大于 0")
	}

	found, err := store.DeleteUserMemory(ctx, userID, in.ID)
	if err != nil {
		return "", err
	}
	if !found {
		return "", fmt.Errorf("记忆 #%d 不存在，请核对已有条目中的编号", in.ID)
	}
	slog.Info("删除用户长期记忆", "userID", userID, "memoryID", in.ID)
	return fmt.Sprintf("已删除记忆 #%d", in.ID), nil
}

func updateSoul(ctx context.Context, store memoryStore, userID int64, in updateSoulArgs) (string, error) {
	if store == nil || userID <= 0 {
		return "", errors.New("记忆存储不可用")
	}
	content, err := validateMemoryContent(in.Content, maxSoulRunes)
	if err != nil {
		return "", err
	}
	if err := store.UpsertUserSoul(ctx, userID, content); err != nil {
		return "", err
	}
	slog.Info("更新用户 SOUL 人格设定", "userID", userID)
	return "已更新 SOUL 人格设定", nil
}

func validateMemoryContent(raw string, maxRunes int) (string, error) {
	content := strings.TrimSpace(raw)
	if content == "" {
		return "", errors.New("content 不能为空")
	}
	if utf8.RuneCountInString(content) > maxRunes {
		return "", fmt.Errorf("content 超过 %d 字符上限", maxRunes)
	}
	return content, nil
}
