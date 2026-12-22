package telegram

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"gin-learn/internal/agent/core"
)

type recordedCall struct {
	method string
	body   map[string]any
}

type fakeHandler struct {
	mu      sync.Mutex
	sent    []string
	stopped bool
}

func (f *fakeHandler) SendMessage(_ context.Context, userID, botID int64, prompt string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, prompt)
	return 1, nil
}

func (f *fakeHandler) Stop(_ context.Context, userID, botID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopped = true
	return nil
}

func newTestTGServer(t *testing.T) (*httptest.Server, *[]recordedCall, *sync.Mutex) {
	t.Helper()
	var (
		mu    sync.Mutex
		calls []recordedCall
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		method := parts[len(parts)-1]
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		calls = append(calls, recordedCall{method: method, body: body})
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
	}))
	t.Cleanup(srv.Close)
	return srv, &calls, &mu
}

func TestHandleMessageWithoutAllowlistRepliesChatID(t *testing.T) {
	srv, calls, mu := newTestTGServer(t)
	h := &fakeHandler{}
	b := New(Config{Token: "tok", BaseURL: srv.URL, UserID: 1, BotID: 2}, h)

	msg := &tgMessage{Text: "hello"}
	msg.Chat.ID = 12345
	b.handleMessage(t.Context(), msg)

	if len(h.sent) != 0 {
		t.Fatalf("未配置白名单时不应触发 SendMessage，实际收到 %v", h.sent)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(*calls) != 1 || (*calls)[0].method != "sendMessage" || !strings.Contains((*calls)[0].body["text"].(string), "12345") {
		t.Fatalf("期望回复 chat_id，实际调用: %+v", *calls)
	}
}

func TestHandleMessageAllowlistAndStop(t *testing.T) {
	srv, calls, mu := newTestTGServer(t)
	h := &fakeHandler{}
	b := New(Config{Token: "tok", BaseURL: srv.URL, UserID: 1, BotID: 2, AllowedChatIDs: []int64{100}}, h)

	unauth := &tgMessage{Text: "evil"}
	unauth.Chat.ID = 999
	b.handleMessage(t.Context(), unauth)

	okMsg := &tgMessage{Text: "hi agent"}
	okMsg.Chat.ID = 100
	b.handleMessage(t.Context(), okMsg)

	stopMsg := &tgMessage{Text: "/stop"}
	stopMsg.Chat.ID = 100
	b.handleMessage(t.Context(), stopMsg)

	if len(h.sent) != 1 || h.sent[0] != "hi agent" {
		t.Fatalf("期望只接收白名单消息，实际: %v", h.sent)
	}
	if !h.stopped {
		t.Fatal("期望 /stop 触发 Stop")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(*calls) != 2 || (*calls)[0].method != "sendChatAction" || (*calls)[1].method != "sendMessage" {
		t.Fatalf("意外的 Telegram API 调用序列: %+v", *calls)
	}
}

func TestNotifyFiltersAndSplits(t *testing.T) {
	srv, calls, mu := newTestTGServer(t)
	b := New(Config{Token: "tok", BaseURL: srv.URL, UserID: 1, BotID: 7, AllowedChatIDs: []int64{100}}, &fakeHandler{})

	b.Notify(t.Context(), 8, core.ChatEventVO{Type: core.EventAnswer, Payload: "other bot"})
	b.Notify(t.Context(), 7, core.ChatEventVO{Type: core.EventToolCall, Payload: "ignored"})

	long := strings.Repeat("你", maxMessageRunes+10)
	b.Notify(t.Context(), 7, core.ChatEventVO{Type: core.EventAnswer, Payload: long})
	b.Notify(t.Context(), 7, core.ChatEventVO{Type: core.EventError, Payload: "boom"})

	mu.Lock()
	defer mu.Unlock()
	if len(*calls) != 3 {
		t.Fatalf("期望发送 3 条（长回复切 2 段 + 1 条错误），实际 %d: %+v", len(*calls), *calls)
	}
	if got := (*calls)[2].body["text"].(string); got != "出错了：boom" {
		t.Fatalf("错误消息格式不符: %q", got)
	}
}

func TestCallRedactsTokenOnNetworkError(t *testing.T) {
	const secret = "123456:SECRET_TOKEN_ABC"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hj, ok := w.(http.Hijacker)
		if !ok {
			t.Fatal("不支持 hijack")
		}
		conn, _, err := hj.Hijack()
		if err != nil {
			t.Fatal(err)
		}
		_ = conn.Close()
	}))
	t.Cleanup(srv.Close)

	b := New(Config{Token: secret, BaseURL: srv.URL, UserID: 1, BotID: 2}, &fakeHandler{})
	err := b.call(t.Context(), "getUpdates", map[string]any{}, nil)
	if err == nil {
		t.Fatal("期望返回网络错误")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("错误信息泄露了 token: %s", err.Error())
	}
}
