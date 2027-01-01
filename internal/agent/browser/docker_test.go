package browser

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fixtureProfileStore struct {
	mu    sync.Mutex
	byUID map[int64]json.RawMessage
	loads atomic.Int32
	saves atomic.Int32
}

func newFixtureProfileStore() *fixtureProfileStore {
	return &fixtureProfileStore{byUID: make(map[int64]json.RawMessage)}
}

func (s *fixtureProfileStore) set(userID int64, state json.RawMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byUID[userID] = state
}

func (s *fixtureProfileStore) get(userID int64) json.RawMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.byUID[userID]
}

func (s *fixtureProfileStore) Load(_ context.Context, userID int64) (json.RawMessage, error) {
	s.loads.Add(1)
	return s.get(userID), nil
}

func (s *fixtureProfileStore) Save(_ context.Context, userID int64, data json.RawMessage) error {
	s.saves.Add(1)
	s.set(userID, data)
	return nil
}

func fixtureSite(t *testing.T, w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	data := "anonymous"
	switch r.URL.Path {
	case "/challenge":
		w.WriteHeader(403)
		data = `<title>Verify</title><iframe src="/embedded"></iframe>`
	case "/embedded":
		data = `<script>parent.localStorage.embedded = 'frame-loaded'</script>`
	case "/denied":
		w.Header().Set("Content-Length", "0")
		w.WriteHeader(403)
		return
	case "/headers":
		if strings.Contains(r.UserAgent(), " Chrome/") && r.Referer() == "http://"+r.Host+"/form" {
			data = "browser headers received"
		}
	case "/redirect", "/authenticate":
		if r.URL.Path == "/authenticate" && (r.Method != "POST" || r.FormValue("pass") != "test-secret") {
			t.Error("missing login form")
		}
		w.Header().Add("Set-Cookie", "sid=private; HttpOnly; Path=/")
		w.Header().Add("Set-Cookie", "theme=dark; Path=/")
		http.Redirect(w, r, "/check", 302)
		return
	case "/check":
		if r.Header.Get("Cookie") != "" {
			data = "unexpected cookies"
			sid, _ := r.Cookie("sid")
			theme, _ := r.Cookie("theme")
			if sid != nil && sid.Value == "private" && theme != nil && theme.Value == "dark" {
				data = `signed-in <h1>Page one</h1><a href='/next'>Next</a><div style='height:850px'></div><p>Bottom</p>`
			}
		}
	case "/logout":
		w.Header().Add("Set-Cookie", "sid=; Path=/; Max-Age=0")
		w.Header().Add("Set-Cookie", "theme=; Path=/; Max-Age=0")
		data = "logged out"
	case "/cors":
		data = `<button style="width:200px;height:50px" onclick="login()">sign in</button>
		<script>
		async function login() {
		  const api = 'http://localhost:'+location.port+'/'
		  const opts = {method:'POST', headers:{'X-Login':'demo'}, body:'test'}
		  try { await fetch(api+'rejected',opts) } catch { localStorage.preflight = 'blocked-write' }
		  const result = await fetch(api+'session',opts)
		  localStorage.login = await result.text()
		  try { await fetch(api+'no-cors') } catch { localStorage.permission = 'blocked-read' }
		}
		</script>`
	case "/rejected":
		if r.Method != "OPTIONS" {
			t.Error("POST reached the site despite a rejected preflight")
		}
	case "/session":
		origin := "http://" + strings.Replace(r.Host, "localhost", "127.0.0.1", 1)
		if r.Header.Get("Origin") != origin {
			t.Error("missing origin")
		}
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Headers", "X-Login")
		w.Header().Set("Access-Control-Allow-Methods", "POST")
		if r.Method == "POST" && r.Header.Get("X-Login") == "demo" {
			data = "login-ok"
		}
	case "/login":
		data = `<form method=post action="/authenticate" style="margin:0"><input name="pass" type="password" style="width:200px;height:50px"><button>Login</button></form>`
	case "/form":
		data = `<input placeholder="query" onkeydown="if(event.key==='Enter') document.title='searched'">
		<select><option>one</option><option>two</option></select>
		<button onclick="document.title=document.querySelector('input').value+' '+document.querySelector('select').value">Go</button>
		<input type=password><form method=post><button>Save</button></form>
		<div style="cursor:pointer" onclick="location.href='/headers'">立即登录</div>
		<script>fetch('/init', {method:'POST'}).then(r=>r.text()).then(text=>document.body.append(text))</script>`
	case "/init":
		if r.Method == http.MethodPost {
			data = "loaded"
		}
	case "/next":
		data = "<h1>Page two</h1>"
	case "/editor":
		data = `<div role="tab">Code</div>
            <div contenteditable="true" aria-label="Editor" style="position:absolute;top:100px;left:20px;width:400px;height:200px;border:1px solid"
                oninput="document.title=this.innerText">template</div>
            <input type="date" oninput="document.title=this.value">`
	case "/custom-editor":
		data = `<div style="cursor:text" aria-label="Draft">delete old code</div>
		<textarea style="position:absolute;left:-1000px">original</textarea>
		<div role="textbox" onclick="document.querySelector('input').focus()">Protected</div>
		<input type="password" style="position:absolute;left:-1000px">
		<script>
		  const display = document.querySelector('div')
		  const input = document.querySelector('textarea')
		  display.onclick = () => input.focus()
		  input.onpaste = event => {
		    event.preventDefault()
		    const code = event.clipboardData.getData('text/plain')
		    if (input.selectionStart === 0 && input.selectionEnd === input.value.length)
		      requestAnimationFrame(() => display.textContent = code)
		  }
		  input.oninput = () => document.title = 'unexpected duplicate input'
		</script>`
	case "/many-controls":
		data = `<style>body{display:grid;grid-template-columns:repeat(8,1fr)}
			button,textarea{min-width:0;height:24px}</style>` +
			strings.Repeat(`<button type="button" aria-label="Toolbar action">x</button>`, 64) +
			`<textarea aria-label="Editor" oninput="document.title=this.value"></textarea>`
	}
	_, _ = io.WriteString(w, data)
}

func TestChromium(t *testing.T) {
	if os.Getenv("BROWSER_INTEGRATION") != "1" {
		t.Skip("run make browser-test to test Chromium in Docker")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fixtureSite(t, w, r)
	}))
	defer server.Close()
	origin := server.URL
	other := strings.Replace(origin, "127.0.0.1", "localhost", 1)
	ctx := t.Context()
	// 部署时工作目录可能只有 Go 可执行文件，不能依赖源码目录里的策略文件。
	t.Chdir(t.TempDir())
	profiles := newFixtureProfileStore()
	// Include a large multi-byte value and an IndexedDB record from a prior context.
	marker := strings.Repeat("已登录", 10000)
	profiles.set(1, json.RawMessage(`{"cookies":[],"origins":[{"origin":"`+origin+`",
 "localStorage":[{"name":"session","value":"`+marker+`"}],
 "indexedDB":[{"name":"prefs","version":1,"stores":[{"name":"user","autoIncrement":false,
 "records":[{"key":"a","value":"persisted-record"}],"indexes":[]}]}]}]}`))

	m, err := NewManager(ctx, "fixture-"+strconv.Itoa(os.Getpid()), profiles)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	for i := range 4 {
		user := int64(1)
		if i == 2 {
			user = 2
		}
		b, err := m.OpenTab(ctx, user)
		if err != nil {
			t.Fatal(err)
		}
		defer b.Close()
		var lastShot []byte
		run := func(op Action, val, expect string, ref ...string) {
			t.Helper()
			snapshot, e := b.Do(ctx, op, val, strings.Join(ref, ""))
			if len(snapshot.PreviewImage) > 0 {
				lastShot = snapshot.PreviewImage
			}
			text := snapshot.Text
			if op != ActionClose && snapshot.MarkedImage == "" {
				t.Fatalf("%s missing marked image: %v", op, e)
			}
			if e != nil || !strings.Contains(text, expect) || strings.Contains(text, "private") || strings.Contains(text, "persisted-record") {
				t.Fatalf("%s expected %q: %v %s", op, expect, e, text)
			}
		}
		finishManual := func() {
			t.Helper()
			if err := b.ClearRefs(ctx); err != nil {
				t.Fatal("clear refs:", err)
			}
			if warning, err := b.SaveState(ctx); err != nil || warning != "" {
				t.Fatalf("save state: %v %q", err, warning)
			}
		}
		if i == 2 {
			run(ActionOpen, origin+"/check", "anonymous")
			run(ActionOpen, origin+"/form", "query")
			run(ActionWait, "loaded", "loaded")
			for _, ref := range []string{"v3:e4", "v3:e5"} {
				if _, err := b.Do(ctx, ActionClick, "", ref); err == nil || !strings.Contains(err.Error(), "USER_REQUIRED") {
					t.Fatal("expected user control", err)
				}
			}
			run(ActionFill, "hello", "v4:e1", "v3:e1")
			run(ActionSelect, "two", "v5:e1", "v4:e2")
			run(ActionClick, "", "hello two", "v5:e3")
			run(ActionPress, "Enter", "searched", "v6:e1")
			run(ActionBack, "", "anonymous")
			run(ActionOpen, origin+"/form", "div 立即登录")
			run(ActionClick, "", "browser headers received", "v9:e6")
			run(ActionOpen, origin+"/login", "password")
			for _, input := range []Input{
				{Kind: InputFrame},
				{Kind: InputDown, X: 50, Y: 25},
				{Kind: InputUp, X: 50, Y: 25},
				{Kind: InputText, Text: "test-secret"},
				{Kind: InputKey, Text: "Enter"},
			} {
				input.Origin = origin
				frame, err := b.Manual(ctx, input)
				if err != nil {
					t.Fatalf("manual %s: %v", input.Kind, err)
				}
				if len(frame.Image) == 0 || frame.Origin != input.Origin {
					t.Fatal("missing operator frame")
				}
			}
			finishManual()
			if !b.Active() || strings.Contains(string(profiles.get(user)), "test-secret") {
				t.Fatal("manual form leaked")
			}
			run(ActionSnapshot, "", "signed-in")
			run(ActionOpen, origin+"/cors", "sign in")
			for _, kind := range []InputKind{InputDown, InputUp, InputFrame} {
				if _, err := b.Manual(ctx, Input{Kind: kind, Origin: origin, X: 50, Y: 25}); err != nil {
					t.Fatal(kind, err)
				}
			}
			finishManual()
			for _, m := range []string{"login-ok", "blocked-read", "blocked-write"} {
				if !strings.Contains(string(profiles.get(user)), m) {
					t.Errorf("missing CORS result %s", m)
				}
			}
			run(ActionOpen, origin+"/challenge", "HTTP_403 Verify")
			if frame, err := b.Manual(ctx, Input{Kind: InputFrame}); err != nil || len(frame.Image) == 0 {
				t.Fatal("missing HTTP error page", err)
			}
			finishManual()
			if !strings.Contains(string(profiles.get(user)), "frame-loaded") {
				t.Fatal("missing embedded frame")
			}
			for _, op := range []Action{ActionOpen, ActionSnapshot} {
				snapshot, err := b.Do(ctx, op, origin+"/denied", "")
				text := snapshot.Text
				if err == nil || !strings.Contains(err.Error(), "HTTP_403") || text != "" {
					t.Fatalf("failed navigation %s: %q %v", op, text, err)
				}
			}
			b.Close()
			continue
		}
		if i == 3 {
			// A fresh container should restore only this user’s saved profile.
			run(ActionOpen, origin+"/check", "signed-in")
			run(ActionOpen, origin+"/logout", "logged out")
			run(ActionClose, "", "页面已释放")
			b, err = m.OpenTab(ctx, user)
			if err != nil {
				t.Fatal(err)
			}
			defer b.Close()
			run(ActionOpen, origin+"/check", "anonymous")
			b.Close()
			if !strings.Contains(string(profiles.get(1)), marker) || !strings.Contains(string(profiles.get(1)), "persisted-record") {
				t.Fatal("localStorage or IndexedDB lost after a cold restart")
			}
			continue
		}
		url := origin + "/redirect"
		if i == 1 {
			url = origin + "/check"
		}
		run(ActionOpen, url, "signed-in")
		if len(lastShot) == 0 {
			t.Fatal("missing preview")
		}
		run(ActionScroll, "down", "Bottom")
		run(ActionScroll, "up", "v3:e1")
		if _, err := b.Do(ctx, ActionFollow, "", "v1:e1"); err == nil {
			t.Fatal("accepted stale reference")
		}
		run(ActionFollow, "", "Page two", "v3:e1")
		run(ActionOpen, other+"/check", "anonymous")
		if i == 0 {
			run(ActionOpen, origin+"/many-controls", "[v6:e65] textarea Editor")
			run(ActionFill, "editor updated", "editor updated", "v6:e65")
			snapshot, err := b.Do(ctx, ActionOpen, origin+"/editor", "")
			if err != nil || !strings.Contains(snapshot.Text, "[v8:e2] contenteditable Editor") {
				t.Fatal(err, snapshot.Text)
			}
			data, err := base64.StdEncoding.DecodeString(snapshot.MarkedImage)
			if err != nil {
				t.Fatal(err)
			}
			img, err := jpeg.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			r, g, blue, _ := img.At(22, 84).RGBA()
			if r <= g || r <= blue {
				t.Fatal("missing editor mark", r, g, blue)
			}
			if _, err := b.Do(ctx, ActionFill, "wrong target", "v8:e1"); err == nil || !strings.Contains(err.Error(), "NOT_EDITABLE") {
				t.Fatal("tab mistaken for editable control", err)
			}
			run(ActionFill, "edited content", "edited content", "v8:e2")
			run(ActionFill, "2026-12-29", "2026-12-29", "v9:e3")
			run(ActionOpen, origin+"/custom-editor", "[v11:e1] textbox Draft")
			code := "int main() {\n    return 0; // 中文\n}"
			snapshot, err = b.Do(ctx, ActionFill, code, "v11:e1")
			if err != nil || !strings.Contains(snapshot.Text, code) || strings.Contains(snapshot.Text, "unexpected duplicate input") {
				t.Fatal("custom editor must receive a single paste", err, snapshot.Text)
			}
			if _, err := b.Do(ctx, ActionFill, "wrong target", "v12:e2"); !errors.Is(err, ErrUserRequired) {
				t.Fatal("sensitive focus target should require user control", err)
			}
		}
		dir := b.session.container.(*container).dir
		if err := b.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("browser directory still present after last tab closed: %v", err)
		}
	}
}

// With only one container, one tab must still be usable while another navigates.
func TestChromiumSharedTabs(t *testing.T) {
	if os.Getenv("BROWSER_INTEGRATION") != "1" {
		t.Skip("run make browser-test")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
	defer cancel()
	loading, unblock := make(chan struct{}), make(chan struct{})
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			close(loading)
			select {
			case <-unblock:
				io.WriteString(w, "slow page")
			case <-r.Context().Done():
			}
			return
		}
		fixtureSite(t, w, r)
	}))
	defer site.Close()
	profiles := newFixtureProfileStore()
	m, err := NewManager(ctx, "tabs-"+sessionID(), profiles)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	a, err := m.OpenTab(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := m.OpenTab(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if _, err := b.Do(ctx, ActionSnapshot, "", ""); err == nil || !strings.Contains(err.Error(), "NO_PAGE") {
		t.Fatalf("expected an existing blank Chromium page before navigation, got %v", err)
	}
	if _, err := a.Do(ctx, ActionOpen, site.URL+"/redirect", ""); err != nil {
		t.Fatal(err)
	}
	slow := make(chan error, 1)
	go func() {
		_, err := a.Do(ctx, ActionOpen, site.URL+"/slow", "")
		slow <- err
	}()
	select {
	case <-loading:
	case err := <-slow:
		t.Fatal("unexpected slow navigation result", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	fast, stop := context.WithTimeout(ctx, 5*time.Second)
	snapshot, err := b.Do(fast, ActionOpen, site.URL+"/check", "")
	stop()
	close(unblock)
	if err != nil || !strings.Contains(snapshot.Text, "signed-in") {
		t.Fatal("second tab blocked or missing login", err, snapshot.Text)
	}
	if err := <-slow; err != nil {
		t.Fatal(err)
	}
	if snapshot, err := a.Do(ctx, ActionSnapshot, "", ""); err != nil || !strings.Contains(snapshot.Text, "slow page") {
		t.Fatal("first tab navigated away", err, snapshot.Text)
	}
	a.Close()
	if snapshot, err := b.Do(ctx, ActionFollow, "", "v1:e1"); err != nil || !strings.Contains(snapshot.Text, "Page two") {
		t.Fatal("lost second tab's refs", err, snapshot.Text)
	}
	if _, err := b.Do(ctx, ActionOpen, site.URL+"/logout", ""); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(profiles.get(1)), "private") {
		t.Fatal("logout not written to shared profile")
	}
}
