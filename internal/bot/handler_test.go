package bot

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"swift/internal/agent/core"
	"swift/internal/middleware"

	"github.com/gin-gonic/gin"
)

type sseFrame struct {
	ID    string
	Event string
	Data  core.ChatEventVO
}

func readSSEFrames(t *testing.T, r io.Reader, want int) []sseFrame {
	t.Helper()
	br := bufio.NewReader(r)
	frames := make([]sseFrame, 0, want)
	var cur sseFrame
	var dataBuf strings.Builder

	for len(frames) < want {
		line, err := br.ReadString('\n')
		if err != nil {
			t.Fatalf("读取 SSE 帧失败（已读 %d/%d）: %v", len(frames), want, err)
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			if dataBuf.Len() > 0 {
				if err := json.Unmarshal([]byte(dataBuf.String()), &cur.Data); err != nil {
					t.Fatalf("解析 SSE data 失败: %v (raw=%q)", err, dataBuf.String())
				}
				frames = append(frames, cur)
				cur = sseFrame{}
				dataBuf.Reset()
			}
			continue
		}
		switch {
		case strings.HasPrefix(line, "id:"):
			cur.ID = strings.TrimSpace(strings.TrimPrefix(line, "id:"))
		case strings.HasPrefix(line, "event:"):
			cur.Event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			if dataBuf.Len() > 0 {
				dataBuf.WriteByte('\n')
			}
			dataBuf.WriteString(strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}
	return frames
}

type allowAllOwner struct{}

func (allowAllOwner) IsOwnedBot(context.Context, int64, int64) bool { return true }

func newTestBotRouter(h *BotHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("X-User-ID", int64(1))
		c.Next()
	})
	owned := r.Group("/api/bot/:bot_id")
	owned.Use(middleware.BotOwner(allowAllOwner{}))
	owned.GET("/stream", h.Stream)
	owned.POST("/send", h.Send)
	return r
}

func TestStreamStopsWhenServerContextCanceled(t *testing.T) {
	serverCtx, stop := context.WithCancel(context.Background())
	defer stop()

	h := NewBotHandler(nil, core.NewEventBus(nil))
	ts := httptest.NewUnstartedServer(newTestBotRouter(h))
	ts.Config.BaseContext = func(net.Listener) context.Context { return serverCtx }
	ts.Start()
	defer ts.Close()

	client := ts.Client()
	client.Timeout = 3 * time.Second
	resp, err := client.Get(ts.URL + "/api/bot/9/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	// 客户端保持连接，停机信号必须让服务端主动结束 SSE。
	stop()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := ts.Config.Shutdown(shutdownCtx); err != nil {
		t.Fatalf("open SSE blocked shutdown: %v", err)
	}
	if _, err := io.Copy(io.Discard, resp.Body); err != nil {
		t.Fatalf("SSE did not end cleanly: %v", err)
	}
}

func TestStreamBackfillsSendBeforeStreamAndDeduplicatesOverlap(t *testing.T) {
	bus := core.NewEventBus(nil)
	now := time.Now().UTC().Truncate(time.Millisecond)

	// 模拟先 Send 再 Stream：在 /stream 查库前，id=1、2、3 已经落库；
	// 同时在 ListHistorySince 执行期间，id=3（重复）和 id=4（新实时事件）被发布到 EventBus。
	store := &fakeServiceStore{
		historySince: func(ctx context.Context, botID, afterID int64) ([]ChatHistory, error) {
			if botID != 42 || afterID != 0 {
				t.Errorf("unexpected ListHistorySince(%d, %d)", botID, afterID)
			}
			// 此时 EventBus 已经订阅就绪，模拟并发产生的重叠事件 3 与更新事件 4 进入 ch 缓冲
			bus.Publish(42, core.ChatEventVO{ID: 3, Type: core.EventAnswer, BotID: 42, Source: SourceUser, Payload: "first answer", At: now})
			bus.Publish(42, core.ChatEventVO{ID: 4, Type: core.EventAnswer, BotID: 42, Source: SourceUser, Payload: "second live", At: now})
			return []ChatHistory{
				{ID: 1, BotID: 42, Role: RoleUser, Source: SourceUser, Content: "hi", CreatedAt: now},
				{ID: 2, BotID: 42, Role: RoleTool, Source: SourceUser, Content: "ok", CreatedAt: now},
				{ID: 3, BotID: 42, Role: RoleAssistant, Source: SourceUser, Content: "first answer", CreatedAt: now},
			}, nil
		},
	}

	sv := NewBotService(store, &fakeWorkerQueue{}, nil)
	h := NewBotHandler(sv, bus)
	ts := httptest.NewServer(newTestBotRouter(h))
	defer ts.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/bot/42/stream?after_id=0", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	// 再推一条晚到的旧事件（id=2，应被去重丢弃）、一条无 ID 的实时错误（应放行且不发 id:）、一条 id=5
	go func() {
		time.Sleep(50 * time.Millisecond)
		bus.Publish(42, core.ChatEventVO{ID: 2, Type: core.EventToolResult, BotID: 42, Payload: "stale dup", At: now})
		bus.Publish(42, core.ChatEventVO{ID: 0, Type: core.EventError, BotID: 42, Payload: "已停止", At: now})
		bus.Publish(42, core.ChatEventVO{ID: 4, Type: core.EventAnswer, BotID: 42, Payload: "dup 4", At: now})
		bus.Publish(42, core.ChatEventVO{ID: 5, Type: core.EventAnswer, BotID: 42, Payload: "final", At: now})
	}()

	frames := readSSEFrames(t, resp.Body, 6)
	want := []struct {
		sseID   string
		evID    int64
		evType  core.EventType
		payload string
	}{
		{"1", 1, core.EventUser, "hi"},
		{"2", 2, core.EventToolResult, "ok"},
		{"3", 3, core.EventAnswer, "first answer"},
		{"4", 4, core.EventAnswer, "second live"},
		{"", 0, core.EventError, "已停止"},
		{"5", 5, core.EventAnswer, "final"},
	}

	for i, w := range want {
		got := frames[i]
		if got.Event != "resp" || got.ID != w.sseID || got.Data.ID != w.evID || got.Data.Type != w.evType || got.Data.Payload != w.payload {
			t.Fatalf("frame[%d] = {id:%q event:%q data:%+v}, want {id:%q evID:%d type:%q payload:%q}",
				i, got.ID, got.Event, got.Data, w.sseID, w.evID, w.evType, w.payload)
		}
	}
}

func TestStreamSupportsLastEventIDHeader(t *testing.T) {
	bus := core.NewEventBus(nil)
	now := time.Now().UTC().Truncate(time.Millisecond)
	store := &fakeServiceStore{
		history: []ChatHistory{
			{ID: 1, BotID: 9, Role: RoleUser, Source: SourceUser, Content: "old", CreatedAt: now},
			{ID: 2, BotID: 9, Role: RoleAssistant, Source: SourceUser, Content: "missed-1", CreatedAt: now},
			{ID: 3, BotID: 9, Role: RoleAssistant, Source: SourceUser, Content: "missed-2", CreatedAt: now},
		},
	}

	sv := NewBotService(store, &fakeWorkerQueue{}, nil)
	h := NewBotHandler(sv, bus)
	ts := httptest.NewServer(newTestBotRouter(h))
	defer ts.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/bot/9/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Last-Event-ID", "1")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	frames := readSSEFrames(t, resp.Body, 2)
	if frames[0].ID != "2" || frames[0].Data.ID != 2 || frames[0].Data.Payload != "missed-1" {
		t.Fatalf("unexpected frame[0]: %+v", frames[0])
	}
	if frames[1].ID != "3" || frames[1].Data.ID != 3 || frames[1].Data.Payload != "missed-2" {
		t.Fatalf("unexpected frame[1]: %+v", frames[1])
	}
}

func TestStreamWithoutCursorSkipsBackfillAndRejectsInvalidCursor(t *testing.T) {
	bus := core.NewEventBus(nil)
	backfillCalled := false
	store := &fakeServiceStore{
		historySince: func(ctx context.Context, botID, afterID int64) ([]ChatHistory, error) {
			backfillCalled = true
			return nil, nil
		},
	}
	sv := NewBotService(store, &fakeWorkerQueue{}, nil)
	h := NewBotHandler(sv, bus)
	ts := httptest.NewServer(newTestBotRouter(h))
	defer ts.Close()

	// 非法 after_id 返回 400
	respBad, err := http.Get(ts.URL + "/api/bot/9/stream?after_id=-5")
	if err != nil {
		t.Fatal(err)
	}
	respBad.Body.Close()
	if respBad.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for negative after_id, got %d", respBad.StatusCode)
	}

	// 不带游标时直接推实时事件，不触发查库回放
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/bot/9/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	bus.Publish(9, core.ChatEventVO{ID: 10, Type: core.EventAnswer, BotID: 9, Payload: "live-only"})
	frames := readSSEFrames(t, resp.Body, 1)
	if backfillCalled {
		t.Fatal("未带游标时不应查询 ListHistorySince 回放全量历史")
	}
	if frames[0].ID != "10" || frames[0].Data.ID != 10 {
		t.Fatalf("实时事件应携带 id=10，实际 %+v", frames[0])
	}
}

func TestSendReturnsPersistedHistoryID(t *testing.T) {
	store := &fakeServiceStore{}
	sv := NewBotService(store, &fakeWorkerQueue{}, nil)
	h := NewBotHandler(sv, core.NewEventBus(nil))
	r := newTestBotRouter(h)

	req := httptest.NewRequest(http.MethodPost, "/api/bot/5/send", strings.NewReader(`{"user_prompt":"hello"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		OK bool  `json:"ok"`
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal body failed: %v", err)
	}
	if !body.OK || body.ID != 1 {
		t.Fatalf("unexpected send response: %+v", body)
	}
}

type sendCaptureStore struct {
	fakeServiceStore
	last BotJob
}

func (s *sendCaptureStore) CreateUserMessageAndJob(ctx context.Context, h *ChatHistory, j *BotJob, n int) error {
	s.last = *j
	return s.fakeServiceStore.CreateUserMessageAndJob(ctx, h, j, n)
}

func TestSendDoesNotSelectBrowser(t *testing.T) {
	store := &sendCaptureStore{}
	h := NewBotHandler(NewBotService(store, &fakeWorkerQueue{}, nil), nil)
	router := newTestBotRouter(h)
	for _, body := range []string{`{"user_prompt":"look up docs"}`, `{"user_prompt":"look up docs","mode":"browser"}`} {
		req := httptest.NewRequest("POST", "/api/bot/1/send", strings.NewReader(body))
		out := httptest.NewRecorder()
		router.ServeHTTP(out, req)
		if out.Code != 202 || store.last.UserID != 1 || store.last.Source != SourceUser {
			t.Fatalf("unexpected response %d, job %+v", out.Code, store.last)
		}
	}
}
