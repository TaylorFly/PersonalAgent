package bot

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"gin-learn/internal/agent/core"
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
	if !browserEvent(ev).Browser || browserEvent(ev).ToolCall.Function.Arguments != "{}" || !strings.Contains(ev.ToolCall.Function.Arguments, "private") {
		t.Fatal("unexpected tool argument redaction")
	}
	ev.ToolCall.Function.Name = "read_file"
	if other := browserEvent(ev); other.Browser || other.ToolCall.Function.Arguments != ev.ToolCall.Function.Arguments {
		t.Fatal("ordinary tool call mutated")
	}
	result := core.NewToolResult("browser_open", openai.ToolMessage("外部网页资料\nhttps://docs.example/\nprivate", "call"), 1)
	text, id := core.ToolResultOf(browserEvent(result).ToolResult)
	if id != "call" || text != "网页来源 https://docs.example/" {
		t.Fatalf("result %q %q", text, id)
	}
	other := core.NewToolResult("read_file", openai.ToolMessage("ordinary result", "file"), 1)
	if got := browserEvent(other); got.Browser || got.ToolResult.OfTool != other.ToolResult.OfTool {
		t.Fatal("ordinary tool result mutated")
	}
	if frameKey(&BotJob{ID: 1, Epoch: 1}) == frameKey(&BotJob{ID: 1, Epoch: 2}) {
		t.Fatal("attempts share preview")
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
