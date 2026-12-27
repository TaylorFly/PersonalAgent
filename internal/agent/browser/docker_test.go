package browser

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

type fixtureProfile struct{ state json.RawMessage }

func (p *fixtureProfile) Acquire(context.Context, string) (json.RawMessage, error) {
	return p.state, nil
}
func (p *fixtureProfile) Save(_ context.Context, data json.RawMessage) error {
	p.state = data
	return nil
}
func (p *fixtureProfile) Release(context.Context) error { return nil }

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
	cfg := Config{Limit: 1, Idle: time.Minute, Image: "gin-browser:dev", Seccomp: "../../../browser-service/seccomp.json"}
	m, err := NewManager(ctx, cfg, "fixture-"+strconv.Itoa(os.Getpid()))
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	// Include a large multi-byte value and an IndexedDB record from a prior context.
	marker := strings.Repeat("已登录", 10000)
	primary := &fixtureProfile{state: json.RawMessage(`{"cookies":[],"origins":[{"origin":"` + origin + `",
 "localStorage":[{"name":"session","value":"` + marker + `"}],
 "indexedDB":[{"name":"prefs","version":1,"stores":[{"name":"user","autoIncrement":false,
 "records":[{"key":"a","value":"persisted-record"}],"indexes":[]}]}]}]}`)}
	for i := range 4 {
		profile := primary
		shot := 0
		user := int64(1)
		if i == 2 {
			user = 2
			profile = &fixtureProfile{}
		}
		b := m.Session(ctx, user, valid, func(img []byte) { shot = len(img) }, profile)
		defer b.Close()
		run := func(op, val, expect string, ref ...string) {
			t.Helper()
			text, e := b.Do(ctx, op, val, strings.Join(ref, ""))
			if e != nil || !strings.Contains(text, expect) || strings.Contains(text, "private") || strings.Contains(text, "persisted-record") {
				t.Fatalf("%s expected %q: %v %s", op, expect, e, text)
			}
		}
		if i == 2 {
			run("open", origin+"/check", "anonymous")
			run("open", origin+"/form", "query")
			run("wait", "loaded", "loaded")
			for _, ref := range []string{"v3:e4", "v3:e5"} {
				if _, err := b.Do(ctx, "click", "", ref); err == nil || !strings.Contains(err.Error(), "USER_REQUIRED") {
					t.Fatal("expected user control", err)
				}
			}
			run("fill", "hello", "v4:e1", "v3:e1")
			run("select", "two", "v5:e1", "v4:e2")
			run("click", "", "hello two", "v5:e3")
			run("press", "Enter", "searched", "v6:e1")
			run("back", "", "anonymous")
			run("open", origin+"/form", "div 立即登录")
			run("click", "", "browser headers received", "v9:e6")
			run("open", origin+"/login", "password")
			shot = 0
			for _, input := range []Input{
				{Kind: "frame"}, {Kind: "down", X: 50, Y: 25}, {Kind: "up", X: 50, Y: 25}, {Kind: "text", Text: "test-secret"},
				{Kind: "key", Text: "Enter"}, {Kind: "finish"},
			} {
				input.Origin = origin
				frame, err := b.Control(ctx, input)
				if err != nil {
					t.Fatalf("control %s: %v", input.Kind, err)
				}
				if input.Kind != "finish" && (len(frame.Image) == 0 || frame.Origin != input.Origin) {
					t.Fatal("missing operator frame")
				}
			}
			if shot != 0 || !b.Active() || strings.Contains(string(profile.state), "test-secret") {
				t.Fatal("manual form leaked")
			}
			run("snapshot", "", "signed-in")
			run("open", origin+"/cors", "sign in")
			for _, kind := range []string{"down", "up", "frame", "finish"} {
				if _, err := b.Control(ctx, Input{Kind: kind, Origin: origin, X: 50, Y: 25}); err != nil {
					t.Fatal(kind, err)
				}
			}
			for _, marker := range []string{"login-ok", "blocked-read", "blocked-write"} {
				if !strings.Contains(string(profile.state), marker) {
					t.Errorf("missing CORS result %s", marker)
				}
			}
			run("open", origin+"/challenge", "HTTP_403 Verify")
			if frame, err := b.Control(ctx, Input{Kind: "frame"}); err != nil || len(frame.Image) == 0 {
				t.Fatal("missing HTTP error page", err)
			}
			if _, err := b.Control(ctx, Input{Kind: "finish"}); err != nil || !strings.Contains(string(profile.state), "frame-loaded") {
				t.Fatal("missing embedded frame", err)
			}
			for _, op := range []string{"open", "snapshot"} {
				text, err := b.Do(ctx, op, origin+"/denied", "")
				if err == nil || !strings.Contains(err.Error(), "HTTP_403") || text != "" {
					t.Fatalf("failed navigation %s: %q %v", op, text, err)
				}
			}
			b.Close()
			continue
		}
		if i == 3 {
			// The intervening user evicted the original container.
			run("open", origin+"/check", "signed-in")
			run("open", origin+"/logout", "logged out")
			run("close", "", "页面已释放")
			run("open", origin+"/check", "anonymous")
			b.Close()
			if !strings.Contains(string(primary.state), marker) || !strings.Contains(string(primary.state), "persisted-record") {
				t.Fatal("localStorage or IndexedDB lost after a cold restart")
			}
			continue
		}
		url := origin + "/redirect"
		if i == 1 {
			url = origin + "/check"
		}
		run("open", url, "signed-in")
		if shot == 0 {
			t.Fatal("missing preview")
		}
		run("scroll", "down", "Bottom")
		run("scroll", "up", "v3:e1")
		if _, err := b.Do(ctx, "follow", "", "v1:e1"); err == nil {
			t.Fatal("accepted stale reference")
		}
		run("follow", "", "Page two", "v3:e1")
		run("open", other+"/check", "anonymous")
		b.Close()
		m.mu.Lock()
		for slot := range m.slots {
			if slot.uses != i+1 {
				t.Errorf("unexpected reuse %d", slot.uses)
			}
		}
		m.mu.Unlock()
	}
}
