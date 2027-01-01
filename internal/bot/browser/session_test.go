package browser

import (
	"context"
	"strings"
	"testing"

	agentbrowser "swift/internal/agent/browser"
	"swift/internal/agent/core"
	"swift/internal/agent/tools"

	"github.com/openai/openai-go/v3"
)

func TestBrowserEventRedaction(t *testing.T) {
	ev := core.ChatEvent{Type: core.EventToolCall}
	ev.ToolCall.Function.Name = "browser_open"
	ev.ToolCall.Function.Arguments = `{"url":"https://docs.example/?token=private"}`
	if got := RedactEvent(ev); !got.Browser || got.ToolCall.Function.Arguments != "{}" || !strings.Contains(ev.ToolCall.Function.Arguments, "private") {
		t.Fatal("unexpected tool argument redaction")
	}
	result := core.NewToolResult("browser_open", openai.ToolMessage("外部网页资料\nhttps://docs.example/\nprivate", "call"), 1)
	got := RedactEvent(result)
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
	b := NewBrowsing(nil, nil, nil)
	owner := browserOwner{1, 2}
	for _, tc := range []struct {
		mode pageMode
		want string
	}{
		{modeAgent, ""},
		{modeManual, "用户正在手动操作"},
		{modeShared, "用户已交还当前页"},
	} {
		b.mu.Lock()
		b.pages[owner] = &botPage{mode: tc.mode}
		b.mu.Unlock()
		hint, release := b.RegisterTools(t.Context(), 1, 2, 0, 0, tools.NewRegistry(), nil)
		release()
		if (tc.want == "" && hint != "") || !strings.Contains(hint, tc.want) {
			t.Errorf("mode %d: unexpected sidebar instructions %q", tc.mode, hint)
		}
	}
}

func TestBrowserWithoutPageOnlyOpenCanCreateTab(t *testing.T) {
	b := NewBrowsing(nil, nil, nil)
	reg := tools.NewRegistry()
	_, release := b.RegisterTools(t.Context(), 1, 2, 0, 0, reg, nil)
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
		if b.hasPage(browserOwner{1, 2}) {
			t.Fatalf("%s left an empty page", name)
		}
	}
}

func TestBrowserCanceledCall(t *testing.T) {
	b := NewBrowsing(nil, nil, nil)
	owner := browserOwner{1, 2}
	reg := tools.NewRegistry()
	ctx, cancel := context.WithCancel(t.Context())
	hint, release := b.RegisterTools(ctx, 1, 2, 0, 0, reg, nil)
	defer release()
	if hint != "" {
		t.Fatalf("unexpected sidebar instructions without a page: %q", hint)
	}
	cancel()

	if _, err := reg.Run(ctx, "browser_snapshot", nil); err != context.Canceled {
		t.Fatalf("expected cancellation, got %v", err)
	}
	if b.hasPage(owner) {
		t.Fatal("canceled call left an empty page")
	}

	page := &botPage{mode: modeManual, tab: &agentbrowser.Tab{}}
	b.mu.Lock()
	b.pages[owner] = page
	b.mu.Unlock()
	if _, err := reg.Run(ctx, "browser_snapshot", nil); err != context.Canceled {
		t.Fatalf("expected cancellation on manual page, got %v", err)
	}
	b.mu.Lock()
	current := b.pages[owner]
	b.mu.Unlock()
	if current != page || page.mode != modeManual {
		t.Fatal("canceled call retired the user's page")
	}
}

func TestExtractLastURL(t *testing.T) {
	meta := []byte(`{"browser":true}`)
	rows := []HistoryRow{
		{Role: "tool", Payload: meta, Content: "网页来源 https://old.example/"},
		{Role: "tool", Payload: meta, Content: "网页来源 https://docs.example/console"},
		{Role: "tool", Payload: meta, Content: "页面已释放"},
		{Role: "tool", Content: "网页来源 https://other.example/"},
		{Role: "assistant", Payload: meta, Content: "网页来源 https://fake.example/"},
	}
	if got := ExtractLastURL(rows); got != "https://docs.example/console" {
		t.Fatalf("got %q", got)
	}
	failed := HistoryRow{Role: "tool", Payload: meta, Content: "ERROR: 网站返回 HTTP_403，响应正文为空，没有可接管的页面"}
	if got := ExtractLastURL(append(rows, failed)); got != "" {
		t.Fatalf("reopened previous site after a failed navigation: %q", got)
	}
	rows[1].Content += "…"
	if got := ExtractLastURL(rows); got != "" {
		t.Fatalf("reopened %q after truncated source", got)
	}
}

func TestLockExistingDuringClose(t *testing.T) {
	b := NewBrowsing(nil, nil, nil)
	owner := browserOwner{1, 2}
	for range 100 {
		p := &botPage{mode: modeAgent}
		b.mu.Lock()
		b.pages[owner] = p
		b.mu.Unlock()

		done := make(chan struct{})
		go func() {
			defer close(done)
			if locked := b.lockExisting(owner); locked != nil {
				if locked.closed {
					t.Error("lockExisting returned a closed page")
				}
				locked.mu.Unlock()
			}
		}()
		p.mu.Lock()
		_ = b.closePageLocked(owner, p)
		p.mu.Unlock()
		<-done
		if b.hasPage(owner) {
			t.Fatal("closed page remained in map")
		}
	}
}
