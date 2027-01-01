package memory

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"swift/internal/agent"
	"swift/internal/agent/tools"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

type fakeStore struct {
	entries map[int64]*Entry
	nextID  int64
	listErr error
}

func newFakeStore() *fakeStore {
	return &fakeStore{entries: map[int64]*Entry{}}
}

func (s *fakeStore) UpsertSoul(_ context.Context, userID int64, content string) error {
	for id := int64(1); id <= s.nextID; id++ {
		if m, ok := s.entries[id]; ok && m.UserID == userID && m.Kind == agent.MemoryKindSoul {
			m.Content = content
			return nil
		}
	}
	s.nextID++
	s.entries[s.nextID] = &Entry{ID: s.nextID, UserID: userID, Kind: agent.MemoryKindSoul, Content: content}
	return nil
}

func (s *fakeStore) DeleteSoul(_ context.Context, userID int64) error {
	for id, m := range s.entries {
		if m.UserID == userID && m.Kind == agent.MemoryKindSoul {
			delete(s.entries, id)
		}
	}
	return nil
}

func (s *fakeStore) List(_ context.Context, userID int64) ([]Entry, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	var out []Entry
	for id := int64(1); id <= s.nextID; id++ {
		if m, ok := s.entries[id]; ok && m.UserID == userID {
			out = append(out, *m)
		}
	}
	return out, nil
}

func (s *fakeStore) Create(_ context.Context, mem *Entry) error {
	s.nextID++
	mem.ID = s.nextID
	cp := *mem
	s.entries[mem.ID] = &cp
	return nil
}

func (s *fakeStore) Update(_ context.Context, userID, id int64, content string) (bool, error) {
	m, ok := s.entries[id]
	if !ok || m.UserID != userID || m.Kind == agent.MemoryKindSoul {
		return false, nil
	}
	m.Content = content
	return true, nil
}

func (s *fakeStore) Delete(_ context.Context, userID, id int64) (bool, error) {
	m, ok := s.entries[id]
	if !ok || m.UserID != userID || m.Kind == agent.MemoryKindSoul {
		return false, nil
	}
	delete(s.entries, id)
	return true, nil
}

func TestMemoryToolsCrossSessionShareAndTenantIsolation(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()

	snap := LoadSnapshot(ctx, store, 10)
	if snap.Soul != agent.DefaultSoul || len(snap.User) != 0 || len(snap.Memory) != 0 {
		t.Fatalf("初始快照不符合预期: %+v", snap)
	}

	regU10 := NewRefineRegistry(store, 10)
	if defs := regU10.ToolDefinitions(); len(defs) != 4 {
		t.Fatalf("期望注册 4 个记忆工具，实际 %d", len(defs))
	}

	out, err := regU10.Run(ctx, "add_memory", json.RawMessage(`{"kind":"user","content":"用户主力语言是 Go"}`))
	if err != nil || !strings.Contains(out.Text, "#1") {
		t.Fatalf("add_memory(user) 失败: out=%q err=%v", out, err)
	}
	out, err = regU10.Run(ctx, "add_memory", json.RawMessage(`{"kind":"memory","content":"项目使用 MySQL 8 和 Redis"}`))
	if err != nil || !strings.Contains(out.Text, "#2") {
		t.Fatalf("add_memory(memory) 失败: out=%q err=%v", out, err)
	}
	out, err = regU10.Run(ctx, "add_memory", json.RawMessage(`{"kind":"user","content":"  用户主力语言是 Go  "}`))
	if err != nil || !strings.Contains(out.Text, "已存在相同记忆 #1") {
		t.Fatalf("重复记忆应去重，得到 out=%q err=%v", out, err)
	}

	out, err = regU10.Run(ctx, "update_soul", json.RawMessage(`{"content":"保持极简与技术导向"}`))
	if err != nil || !strings.Contains(out.Text, "SOUL") {
		t.Fatalf("update_soul 失败: out=%q err=%v", out, err)
	}
	if _, err := regU10.Run(ctx, "delete_memory", json.RawMessage(`{"id":3}`)); err == nil {
		t.Fatal("delete_memory 不应允许删除 soul 记录")
	}

	snap10 := LoadSnapshot(ctx, store, 10)
	if snap10.Soul != "保持极简与技术导向" || len(snap10.User) != 1 || len(snap10.Memory) != 1 {
		t.Fatalf("跨会话快照不符: %+v", snap10)
	}

	snap20 := LoadSnapshot(ctx, store, 20)
	if snap20.Soul != agent.DefaultSoul || len(snap20.User) != 0 || len(snap20.Memory) != 0 {
		t.Fatalf("其他用户不应看到用户 10 的记忆: %+v", snap20)
	}
	regU20 := NewRefineRegistry(store, 20)
	if _, err := regU20.Run(ctx, "update_memory", json.RawMessage(`{"id":1,"content":"越权篡改"}`)); err == nil {
		t.Fatal("跨用户 update_memory 应被拒绝")
	}
	if _, err := regU20.Run(ctx, "delete_memory", json.RawMessage(`{"id":1}`)); err == nil {
		t.Fatal("跨用户 delete_memory 应被拒绝")
	}

	if _, err := regU10.Run(ctx, "update_memory", json.RawMessage(`{"id":1,"content":"用户主力语言是 Go 和 Rust"}`)); err != nil {
		t.Fatalf("update_memory 失败: %v", err)
	}
	if _, err := regU10.Run(ctx, "delete_memory", json.RawMessage(`{"id":2}`)); err != nil {
		t.Fatalf("delete_memory 失败: %v", err)
	}
	snap10 = LoadSnapshot(ctx, store, 10)
	if len(snap10.User) != 1 || snap10.User[0].Content != "用户主力语言是 Go 和 Rust" || len(snap10.Memory) != 0 {
		t.Fatalf("更新删除后快照不符: %+v", snap10)
	}
}

func TestMemoryToolsValidationAndGracefulFallback(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	reg := NewRefineRegistry(store, 7)

	for _, tc := range []struct {
		tool string
		args string
	}{
		{"add_memory", `{"kind":"invalid","content":"x"}`},
		{"add_memory", `{"kind":"soul","content":"x"}`},
		{"add_memory", `{"kind":"user","content":"   "}`},
		{"update_soul", `{"content":""}`},
		{"update_memory", `{"id":0,"content":"abc"}`},
		{"delete_memory", `{"id":999}`},
	} {
		if _, err := reg.Run(ctx, tc.tool, json.RawMessage(tc.args)); err == nil {
			t.Fatalf("%s(%s) 应报错", tc.tool, tc.args)
		}
	}

	store.listErr = errors.New("db down")
	snap := LoadSnapshot(ctx, store, 7)
	if snap.Soul != agent.DefaultSoul || len(snap.User) != 0 || len(snap.Memory) != 0 {
		t.Fatalf("数据库异常时应安全降级，实际: %+v", snap)
	}
}

func TestChatMemoryToolsAndHTTPCrud(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	reg := tools.NewRegistry()
	RegisterChatTools(store, 1, reg)

	if defs := reg.ToolDefinitions(); len(defs) != 5 {
		t.Fatalf("主对话应注册 5 个记忆工具，实际 %d", len(defs))
	}
	if _, err := reg.Run(ctx, "add_memory", json.RawMessage(`{"kind":"user","content":"常驻上海"}`)); err != nil {
		t.Fatalf("add_memory 失败: %v", err)
	}
	out, err := reg.Run(ctx, "list_memories", json.RawMessage(`{}`))
	if err != nil || !strings.Contains(out.Text, "[#1] 常驻上海") {
		t.Fatalf("list_memories 结果不符: out=%q err=%v", out.Text, err)
	}

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("X-User-ID", int64(1)); c.Next() })
	h := NewHandler(NewService(store))
	r.GET("/api/memories", h.List)
	r.POST("/api/memories", h.Create)
	r.PUT("/api/memories/:memory_id", h.Update)
	r.DELETE("/api/memories/:memory_id", h.Delete)
	r.PUT("/api/soul", h.UpdateSoul)

	do := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	if rec := do(http.MethodPost, "/api/memories", `{"kind":"memory","content":"喜欢美式"}`); rec.Code != 200 {
		t.Fatalf("创建记忆失败: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodPut, "/api/soul", `{"content":"极简技术风"}`); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"is_custom_soul":true`) {
		t.Fatalf("更新 SOUL 失败: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodGet, "/api/memories", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "极简技术风") {
		t.Fatalf("列出记忆失败: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodPut, "/api/memories/1", `{"content":"常驻北京"}`); rec.Code != 200 {
		t.Fatalf("更新记忆失败: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodDelete, "/api/memories/1", ""); rec.Code != 200 {
		t.Fatalf("删除记忆失败: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodDelete, "/api/memories/1", ""); rec.Code != 404 {
		t.Fatalf("重复删除应返回 404，实际 %d", rec.Code)
	}
	if rec := do(http.MethodPut, "/api/soul", `{"content":""}`); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"is_custom_soul":false`) {
		t.Fatalf("重置 SOUL 失败: %d %s", rec.Code, rec.Body.String())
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

		repo := NewRepository(conn)
		ctx := t.Context()

		if snap := LoadSnapshot(ctx, repo, 100); snap.Soul != agent.DefaultSoul {
			t.Fatalf("未设置 SOUL 时应回退默认设定，实际 %q", snap.Soul)
		}
		if err := repo.UpsertSoul(ctx, 100, "直接简洁"); err != nil {
			t.Fatal(err)
		}
		if err := repo.UpsertSoul(ctx, 100, "更加温和"); err != nil {
			t.Fatal(err)
		}
		rows, err := repo.List(ctx, 100)
		if err != nil || len(rows) != 1 || rows[0].Kind != agent.MemoryKindSoul || rows[0].Content != "更加温和" {
			t.Fatalf("SOUL upsert 结果不符: %+v, %v", rows, err)
		}
		soulID := rows[0].ID

		if ok, err := repo.Delete(ctx, 100, soulID); err != nil || ok {
			t.Fatalf("Delete 不应删除 soul 记录: ok=%v err=%v", ok, err)
		}

		mem := Entry{UserID: 100, Kind: agent.MemoryKindUser, Content: "喜欢 Go"}
		if err := repo.Create(ctx, &mem); err != nil || mem.ID == 0 {
			t.Fatalf("Create 失败: %+v, %v", mem, err)
		}
		if ok, err := repo.Update(ctx, 100, mem.ID, "喜欢 Go"); err != nil || !ok {
			t.Fatalf("相同内容更新应返回 true: ok=%v err=%v", ok, err)
		}
		if ok, err := repo.Update(ctx, 100, mem.ID, "喜欢 Go 和 SQL"); err != nil || !ok {
			t.Fatalf("正常更新失败: ok=%v err=%v", ok, err)
		}
		if ok, err := repo.Update(ctx, 200, mem.ID, "越权"); err != nil || ok {
			t.Fatalf("跨用户更新应返回 false: ok=%v err=%v", ok, err)
		}
		if ok, err := repo.Delete(ctx, 200, mem.ID); err != nil || ok {
			t.Fatalf("跨用户删除应返回 false: ok=%v err=%v", ok, err)
		}
		if ok, err := repo.Delete(ctx, 100, mem.ID); err != nil || !ok {
			t.Fatalf("本人删除失败: ok=%v err=%v", ok, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
