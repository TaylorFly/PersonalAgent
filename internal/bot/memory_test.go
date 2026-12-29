package bot

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"gin-learn/internal/agent"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

type fakeMemoryStore struct {
	entries map[int64]*UserMemory
	nextID  int64
	listErr error
}

func newFakeMemoryStore() *fakeMemoryStore {
	return &fakeMemoryStore{
		entries: map[int64]*UserMemory{},
	}
}

func (s *fakeMemoryStore) UpsertUserSoul(_ context.Context, userID int64, content string) error {
	for id := int64(1); id <= s.nextID; id++ {
		if m, ok := s.entries[id]; ok && m.UserID == userID && m.Kind == agent.MemoryKindSoul {
			m.Content = content
			return nil
		}
	}
	s.nextID++
	s.entries[s.nextID] = &UserMemory{
		ID:      s.nextID,
		UserID:  userID,
		Kind:    agent.MemoryKindSoul,
		Content: content,
	}
	return nil
}

func (s *fakeMemoryStore) ListUserMemories(_ context.Context, userID int64) ([]UserMemory, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	var out []UserMemory
	for id := int64(1); id <= s.nextID; id++ {
		if m, ok := s.entries[id]; ok && m.UserID == userID {
			out = append(out, *m)
		}
	}
	return out, nil
}

func (s *fakeMemoryStore) CreateUserMemory(_ context.Context, mem *UserMemory) error {
	s.nextID++
	mem.ID = s.nextID
	cp := *mem
	s.entries[mem.ID] = &cp
	return nil
}

func (s *fakeMemoryStore) UpdateUserMemory(_ context.Context, userID, id int64, content string) (bool, error) {
	m, ok := s.entries[id]
	if !ok || m.UserID != userID || m.Kind == agent.MemoryKindSoul {
		return false, nil
	}
	m.Content = content
	return true, nil
}

func (s *fakeMemoryStore) DeleteUserMemory(_ context.Context, userID, id int64) (bool, error) {
	m, ok := s.entries[id]
	if !ok || m.UserID != userID || m.Kind == agent.MemoryKindSoul {
		return false, nil
	}
	delete(s.entries, id)
	return true, nil
}

func TestMemoryToolsCrossSessionShareAndTenantIsolation(t *testing.T) {
	ctx := context.Background()
	store := newFakeMemoryStore()

	// 未设置时默认回退 DefaultSoul
	snap := loadMemorySnapshot(ctx, store, 10)
	if snap.Soul != agent.DefaultSoul || len(snap.User) != 0 || len(snap.Memory) != 0 {
		t.Fatalf("初始快照不符合预期: %+v", snap)
	}

	regU10 := newMemoryRegistry(store, 10)
	if defs := regU10.ToolDefinitions(); len(defs) != 4 {
		t.Fatalf("期望注册 4 个记忆工具，实际 %d", len(defs))
	}

	// 用户 10 在会话 A 中写入 USER / MEMORY / SOUL
	out, err := regU10.Run(ctx, "add_memory", json.RawMessage(`{"kind":"user","content":"用户主力语言是 Go"}`))
	if err != nil || !strings.Contains(out.Text, "#1") {
		t.Fatalf("add_memory(user) 失败: out=%q err=%v", out, err)
	}
	out, err = regU10.Run(ctx, "add_memory", json.RawMessage(`{"kind":"memory","content":"项目使用 MySQL 8 和 Redis"}`))
	if err != nil || !strings.Contains(out.Text, "#2") {
		t.Fatalf("add_memory(memory) 失败: out=%q err=%v", out, err)
	}
	// 重复内容去重
	out, err = regU10.Run(ctx, "add_memory", json.RawMessage(`{"kind":"user","content":"  用户主力语言是 Go  "}`))
	if err != nil || !strings.Contains(out.Text, "已存在相同记忆 #1") {
		t.Fatalf("重复记忆应去重，得到 out=%q err=%v", out, err)
	}

	out, err = regU10.Run(ctx, "update_soul", json.RawMessage(`{"content":"保持极简与技术导向"}`))
	if err != nil || !strings.Contains(out.Text, "SOUL") {
		t.Fatalf("update_soul 失败: out=%q err=%v", out, err)
	}
	// 不能用 delete_memory 误删 SOUL 记录 (#3)
	if _, err := regU10.Run(ctx, "delete_memory", json.RawMessage(`{"id":3}`)); err == nil {
		t.Fatal("delete_memory 不应允许删除 soul 记录")
	}

	// 同一用户在会话 B 中读取，应立刻看到一致的 SOUL / USER / MEMORY
	snap10 := loadMemorySnapshot(ctx, store, 10)
	if snap10.Soul != "保持极简与技术导向" {
		t.Fatalf("SOUL 未跨会话同步: %q", snap10.Soul)
	}
	if len(snap10.User) != 1 || snap10.User[0].ID != 1 || snap10.User[0].Content != "用户主力语言是 Go" {
		t.Fatalf("USER 记忆不符合预期: %+v", snap10.User)
	}
	if len(snap10.Memory) != 1 || snap10.Memory[0].ID != 2 || snap10.Memory[0].Content != "项目使用 MySQL 8 和 Redis" {
		t.Fatalf("MEMORY 记忆不符合预期: %+v", snap10.Memory)
	}

	// 用户 20 看不到用户 10 的记忆，也无法越权修改或删除 #1
	snap20 := loadMemorySnapshot(ctx, store, 20)
	if snap20.Soul != agent.DefaultSoul || len(snap20.User) != 0 || len(snap20.Memory) != 0 {
		t.Fatalf("其他用户不应看到用户 10 的记忆: %+v", snap20)
	}
	regU20 := newMemoryRegistry(store, 20)
	if _, err := regU20.Run(ctx, "update_memory", json.RawMessage(`{"id":1,"content":"越权篡改"}`)); err == nil {
		t.Fatal("跨用户 update_memory 应被拒绝")
	}
	if _, err := regU20.Run(ctx, "delete_memory", json.RawMessage(`{"id":1}`)); err == nil {
		t.Fatal("跨用户 delete_memory 应被拒绝")
	}

	// 用户 10 自己更新 #1 并删除 #2
	if _, err := regU10.Run(ctx, "update_memory", json.RawMessage(`{"id":1,"content":"用户主力语言是 Go 和 Rust"}`)); err != nil {
		t.Fatalf("update_memory 失败: %v", err)
	}
	if _, err := regU10.Run(ctx, "delete_memory", json.RawMessage(`{"id":2}`)); err != nil {
		t.Fatalf("delete_memory 失败: %v", err)
	}

	snap10 = loadMemorySnapshot(ctx, store, 10)
	if len(snap10.User) != 1 || snap10.User[0].Content != "用户主力语言是 Go 和 Rust" {
		t.Fatalf("更新后的 USER 记忆不符合预期: %+v", snap10.User)
	}
	if len(snap10.Memory) != 0 {
		t.Fatalf("删除后 MEMORY 应为空，实际: %+v", snap10.Memory)
	}
}

func TestMemoryToolsValidationAndGracefulFallback(t *testing.T) {
	ctx := context.Background()
	store := newFakeMemoryStore()
	reg := newMemoryRegistry(store, 7)

	if _, err := reg.Run(ctx, "add_memory", json.RawMessage(`{"kind":"invalid","content":"x"}`)); err == nil {
		t.Fatal("非法 kind 应报错")
	}
	if _, err := reg.Run(ctx, "add_memory", json.RawMessage(`{"kind":"soul","content":"x"}`)); err == nil {
		t.Fatal("add_memory 不应允许直接新增 soul")
	}
	if _, err := reg.Run(ctx, "add_memory", json.RawMessage(`{"kind":"user","content":"   "}`)); err == nil {
		t.Fatal("空白 content 应报错")
	}
	if _, err := reg.Run(ctx, "update_soul", json.RawMessage(`{"content":""}`)); err == nil {
		t.Fatal("空白 SOUL 应报错")
	}
	if _, err := reg.Run(ctx, "update_memory", json.RawMessage(`{"id":0,"content":"abc"}`)); err == nil {
		t.Fatal("非正数 id 应报错")
	}
	if _, err := reg.Run(ctx, "delete_memory", json.RawMessage(`{"id":999}`)); err == nil {
		t.Fatal("删除不存在的 id 应报错")
	}

	// 查询失败时应降级为 DefaultSoul + 空列表，不能阻断对话
	store.listErr = errors.New("db down")
	snap := loadMemorySnapshot(ctx, store, 7)
	if snap.Soul != agent.DefaultSoul || len(snap.User) != 0 || len(snap.Memory) != 0 {
		t.Fatalf("数据库异常时应安全降级，实际: %+v", snap)
	}
}

// 使用已执行迁移的 MySQL 测试库，在同一连接的临时表中验证单表 CRUD、幂等更新与跨用户隔离。
func TestUserMemoryRepositoryMySQL(t *testing.T) {
	dsn := os.Getenv("BOT_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("设置 BOT_TEST_MYSQL_DSN 以运行 MySQL 集成测试")
	}
	db, err := gorm.Open(mysql.Open(dsn))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	err = db.Connection(func(conn *gorm.DB) error {
		conn = conn.Session(&gorm.Session{NewDB: true})
		if err := conn.Exec("CREATE TEMPORARY TABLE tpl_user_memories LIKE user_memories").Error; err != nil {
			return err
		}
		if err := conn.Exec("CREATE TEMPORARY TABLE user_memories LIKE tpl_user_memories").Error; err != nil {
			return err
		}

		repo := NewBotRepository(conn)
		ctx := t.Context()

		if snap := loadMemorySnapshot(ctx, repo, 100); snap.Soul != agent.DefaultSoul {
			t.Fatalf("未设置 SOUL 时应回退默认设定，实际 %q", snap.Soul)
		}
		if err := repo.UpsertUserSoul(ctx, 100, "直接简洁"); err != nil {
			t.Fatal(err)
		}
		if err := repo.UpsertUserSoul(ctx, 100, "更加温和"); err != nil {
			t.Fatal(err)
		}
		rows, err := repo.ListUserMemories(ctx, 100)
		if err != nil || len(rows) != 1 || rows[0].Kind != agent.MemoryKindSoul || rows[0].Content != "更加温和" {
			t.Fatalf("SOUL upsert 结果不符: %+v, %v", rows, err)
		}
		soulID := rows[0].ID

		// soul 记录不能被 update_memory / delete_memory 误操作
		if ok, err := repo.DeleteUserMemory(ctx, 100, soulID); err != nil || ok {
			t.Fatalf("DeleteUserMemory 不应删除 soul 记录: ok=%v err=%v", ok, err)
		}

		mem := UserMemory{UserID: 100, Kind: agent.MemoryKindUser, Content: "喜欢 Go"}
		if err := repo.CreateUserMemory(ctx, &mem); err != nil || mem.ID == 0 {
			t.Fatalf("CreateUserMemory 失败: %+v, %v", mem, err)
		}
		// 相同内容更新也应返回 found=true（避免 MySQL RowsAffected=0 误判不存在）
		if ok, err := repo.UpdateUserMemory(ctx, 100, mem.ID, "喜欢 Go"); err != nil || !ok {
			t.Fatalf("相同内容更新应返回 true: ok=%v err=%v", ok, err)
		}
		if ok, err := repo.UpdateUserMemory(ctx, 100, mem.ID, "喜欢 Go 和 SQL"); err != nil || !ok {
			t.Fatalf("正常更新失败: ok=%v err=%v", ok, err)
		}
		// 跨用户隔离
		if ok, err := repo.UpdateUserMemory(ctx, 200, mem.ID, "越权"); err != nil || ok {
			t.Fatalf("跨用户更新应返回 false: ok=%v err=%v", ok, err)
		}
		if ok, err := repo.DeleteUserMemory(ctx, 200, mem.ID); err != nil || ok {
			t.Fatalf("跨用户删除应返回 false: ok=%v err=%v", ok, err)
		}
		if ok, err := repo.DeleteUserMemory(ctx, 100, mem.ID); err != nil || !ok {
			t.Fatalf("本人删除失败: ok=%v err=%v", ok, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
