package bot

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"gin-learn/internal/agent/browser"
	"gin-learn/internal/agent/core"
	"gin-learn/internal/agent/tools"
	"github.com/openai/openai-go/v3"
)

type browserStore struct {
	fakeServiceStore
	last BotJob
}

func (s *browserStore) CreateUserMessageAndJob(ctx context.Context, h *ChatHistory, j *BotJob, n int) error {
	s.last = *j
	return s.fakeServiceStore.CreateUserMessageAndJob(ctx, h, j, n)
}

func TestSendDoesNotSelectBrowser(t *testing.T) {
	store := &browserStore{}
	h := NewBotHandler(NewBotService(store, &fakeWorkerQueue{}, nil), nil, &Browsing{})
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

func TestBrowserEventRedaction(t *testing.T) {
	ev := core.ChatEvent{Type: core.EventToolCall}
	ev.ToolCall.Function.Name = "browser_open"
	ev.ToolCall.Function.Arguments = `{"url":"https://docs.example/?token=private"}`
	if got := browserEvent(ev); !got.Browser || got.ToolCall.Function.Arguments != "{}" || !strings.Contains(ev.ToolCall.Function.Arguments, "private") {
		t.Fatal("unexpected tool argument redaction")
	}
	result := core.NewToolResult("browser_open", openai.ToolMessage("外部网页资料\nhttps://docs.example/\nprivate", "call"), 1)
	got := browserEvent(result)
	text, id := core.ToolResultOf(got.ToolResult)
	if !got.Browser || id != "call" || text != "网页来源 https://docs.example/" {
		t.Fatalf("result %q %q", text, id)
	}
}

func TestBrowserFrameKey(t *testing.T) {
	key := frameKey(1, 2, 3)
	if key == frameKey(4, 2, 3) || key == frameKey(1, 4, 3) || key == frameKey(1, 2, 4) {
		t.Fatal("different bots, jobs or attempts share a preview")
	}
}

func TestRegisterBrowserSidebarInstructions(t *testing.T) {
	w := Worker{browsing: &Browsing{}}
	job := BotJob{UserID: 1, BotID: 2}
	owner := browserOwner{job.UserID, job.BotID}
	for _, tc := range []struct {
		mode pageMode
		want string
	}{
		{jobPage, ""},
		{manualPage, "用户正在手动操作"},
		{sharedPage, "用户已交还当前页"},
	} {
		w.browsing.pages.Store(owner, &livePage{mode: tc.mode})
		hint, release := w.registerBrowser(t.Context(), &job, tools.NewRegistry())
		release()
		if (tc.want == "" && hint != "") || !strings.Contains(hint, tc.want) {
			t.Errorf("mode %d: unexpected sidebar instructions %q", tc.mode, hint)
		}
	}
}

func TestBrowserWithoutPageOnlyOpenCanCreateTab(t *testing.T) {
	w := Worker{browsing: &Browsing{}}
	job := BotJob{UserID: 1, BotID: 2}
	reg := tools.NewRegistry()
	_, release := w.registerBrowser(t.Context(), &job, reg)
	defer release()
	for _, name := range []string{"browser_snapshot", "browser_close", "browser_back"} {
		result, err := reg.Run(t.Context(), name, nil)
		text := result.Text
		if name == "browser_close" {
			if err != nil || text != "页面已释放" {
				t.Fatalf("close without a tab: %q, %v", text, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), "browser_open") {
			t.Fatalf("%s without a tab: %v", name, err)
		}
		if _, ok := w.browsing.pages.Load(browserOwner{job.UserID, job.BotID}); ok {
			t.Fatalf("%s left an empty page", name)
		}
	}
}

func TestBrowserCanceledCall(t *testing.T) {
	w := Worker{browsing: &Browsing{}}
	job := BotJob{UserID: 1, BotID: 2}
	owner := browserOwner{job.UserID, job.BotID}
	reg := tools.NewRegistry()
	ctx, cancel := context.WithCancel(t.Context())
	hint, release := w.registerBrowser(ctx, &job, reg)
	defer release()
	if hint != "" {
		t.Fatalf("unexpected sidebar instructions without a page: %q", hint)
	}
	cancel()

	if _, err := reg.Run(ctx, "browser_snapshot", nil); err != context.Canceled {
		t.Fatalf("expected cancellation, got %v", err)
	}
	if _, ok := w.browsing.pages.Load(owner); ok {
		t.Fatal("canceled call left an empty page")
	}

	page := &livePage{mode: manualPage, tab: &browser.Tab{}}
	w.browsing.pages.Store(owner, page)
	if _, err := reg.Run(ctx, "browser_snapshot", nil); err != context.Canceled {
		t.Fatalf("expected cancellation on manual page, got %v", err)
	}
	if current, _ := w.browsing.pages.Load(owner); current != page || page.mode != manualPage {
		t.Fatal("canceled call retired the user's page")
	}
}

func TestLastBrowserURL(t *testing.T) {
	meta := []byte(`{"browser":true}`)
	rows := []ChatHistory{
		{Role: RoleTool, Payload: meta, Content: "网页来源 https://old.example/"},
		{Role: RoleTool, Payload: meta, Content: "网页来源 https://docs.example/console"},
		{Role: RoleTool, Payload: meta, Content: "页面已释放"},
		{Role: RoleTool, Content: "网页来源 https://other.example/"},
		{Role: RoleAssistant, Payload: meta, Content: "网页来源 https://fake.example/"},
	}
	if got := lastBrowserURL(rows); got != "https://docs.example/console" {
		t.Fatalf("got %q", got)
	}
	failed := ChatHistory{Role: RoleTool, Payload: meta, Content: "ERROR: 网站返回 HTTP_403，响应正文为空，没有可接管的页面"}
	if got := lastBrowserURL(append(rows, failed)); got != "" {
		t.Fatalf("reopened previous site after a failed navigation: %q", got)
	}
	rows[1].Content += "…"
	if got := lastBrowserURL(rows); got != "" {
		t.Fatalf("reopened %q after truncated source", got)
	}
}

func TestBrowserFlagMatchesLiveAndHistory(t *testing.T) {
	bus := core.NewEventBus(nil)
	ch, unsub, err := bus.Subscribe(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	defer unsub()
	var row ChatHistory
	w := Worker{bus: bus, coord: &fakeCoord{nodeID: "node"}, repo: &fakeWorkerStore{
		appendHistFn: func(_ context.Context, _ int64, _ string, _ int64, h *ChatHistory) (bool, error) {
			row = *h
			return true, nil
		},
	}}
	call := core.ChatEvent{Type: core.EventToolCall, BotID: 1}
	call.ToolCall.Function.Name = "browser_open"
	answer := core.NewAnswer("网页标题", 1)
	answer.Browser = true
	for _, event := range []core.ChatEvent{
		browserEvent(call),
		browserEvent(core.NewToolResult("browser_open", openai.ToolMessage("网页来源 https://example.com", "a"), 1)),
		core.NewToolResult("read_file", openai.ToolMessage("网页来源 https://example.com", "b"), 1),
		answer,
	} {
		w.publish(t.Context(), &BotJob{ID: 1, BotID: 1}, event, nil, nil)
		history, err := rowToVO(row)
		if err != nil {
			t.Fatal(err)
		}
		select {
		case live := <-ch:
			if live.Browser != event.Browser || history.Browser != event.Browser || history.Type != live.Type {
				t.Fatalf("browser=%t live=%+v history=%+v", event.Browser, live, history)
			}
		default:
			t.Fatal("missing live event")
		}
	}
}

func TestLockPageDuringRetirement(t *testing.T) {
	var b Browsing
	owner := browserOwner{1, 2}
	for range 8 {
		t.Run("waiter", func(t *testing.T) {
			t.Parallel()
			for range 100 {
				page := b.lockPage(owner)
				current, _ := b.pages.Load(owner)
				if current != page || page.mode != jobPage {
					page.Unlock()
					t.Fatal("locked a retired page")
				}
				b.retirePage(owner, page)
				page.Unlock()
			}
		})
	}
}
