package bot

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"gin-learn/internal/agent/browser"
	"gin-learn/internal/agent/tools"
	"gin-learn/internal/config"
	"gin-learn/internal/user"
	"gin-learn/internal/util"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func controlServer(t *testing.T, b *Browsing) (*util.Manager, func(string, int64) *websocket.Conn) {
	t.Helper()
	auth, err := util.NewManager(strings.Repeat("x", 32))
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	r.GET("/control", NewBotHandler(nil, nil, b).BrowserControl(auth))
	server := httptest.NewServer(r)
	t.Cleanup(server.Close)
	return auth, func(token string, bot int64) *websocket.Conn {
		t.Helper()
		ctx := t.Context()
		conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http")+"/control", nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.CloseNow() })
		if err := wsjson.Write(ctx, conn, map[string]string{"token": token, "botId": strconv.FormatInt(bot, 10)}); err != nil {
			t.Fatal(err)
		}
		return conn
	}
}

func TestBrowserControlRejectsInvalidToken(t *testing.T) {
	_, dial := controlServer(t, &Browsing{})
	conn := dial("invalid", 0)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if _, _, err := conn.Read(ctx); err == nil || ctx.Err() != nil {
		t.Fatal("invalid token accepted")
	}
}

func TestBrowserControlMySQL(t *testing.T) {
	dsn := os.Getenv("BROWSER_TEST_MYSQL_DSN")
	if dsn == "" || os.Getenv("BROWSER_INTEGRATION") != "1" {
		t.Skip("requires disposable MySQL and Docker")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	db, err := gorm.Open(mysql.Open(dsn))
	check(err)
	pool, err := db.DB()
	check(err)
	defer pool.Close()
	u := user.User{Account: rand.Text(), Password: "test"}
	check(db.Create(&u).Error)
	defer db.Delete(&u)
	bot := Bot{UserID: u.ID, Name: rand.Text()}
	check(db.Create(&bot).Error)
	key := make([]byte, 32)
	rand.Read(key)
	t.Setenv("BROWSER_STATE_KEY", base64.StdEncoding.EncodeToString(key))
	aead, err := config.BrowserStateCipher()
	check(err)
	m, err := browser.NewManager(ctx, browser.Config{Limit: 1, Idle: time.Minute, Image: "gin-browser:dev", Seccomp: "../../browser-service/seccomp.json"}, rand.Text())
	check(err)
	defer m.Close()
	b := NewBrowsing(m, NewBotRepository(db), nil, aead)
	auth, dial := controlServer(t, b)
	other, err := auth.Issue(u.ID + 1)
	check(err)
	if _, _, err := dial(other, bot.ID).Read(ctx); err == nil || ctx.Err() != nil {
		t.Fatal("another user's bot accepted")
	}
	token, err := auth.Issue(u.ID)
	check(err)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login" {
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "signed-in", Path: "/"})
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<input id="draft" autofocus><textarea>private-draft</textarea><div contenteditable>private-input</div>
<script>if(location.hash==="#/dashboard") document.body.append("剩余流量 7.5 GB")</script>
<div style="height:790px"></div>
<input id="answer" placeholder="answer">
<button onclick="document.title=draft.value+' '+answer.value+' '+window.scrollY">Apply</button>
<div style="height:700px"></div>`))
	}))
	defer site.Close()
	conn := dial(token, 0)
	check(wsjson.Read(ctx, conn, &browser.Frame{}))
	conn.CloseNow()
	conn = dial(token, bot.ID)
	var frame browser.Frame
	check(wsjson.Read(ctx, conn, &frame))
	if frame.Origin != "" {
		t.Fatal("expected blank browser")
	}
	check(wsjson.Write(ctx, conn, browser.Input{Kind: "navigate", Text: site.URL + "/login?private-query#/dashboard"}))
	check(wsjson.Read(ctx, conn, &frame))
	if frame.Origin != site.URL || len(frame.Image) == 0 {
		t.Fatal("missing navigated frame")
	}
	// An independent chat turn should only read this live SPA, never reopen it.
	deadline := time.Now().Add(time.Minute)
	job := BotJob{BotID: bot.ID, UserID: u.ID, OwnerNode: "test", Epoch: 1, Status: JobStatusRunning, Source: SourceUser, LeaseUntil: &deadline}
	check(db.Create(&job).Error)
	worker := Worker{browsing: b, coord: &fakeCoord{nodeID: "test"}}
	readDashboard := func() {
		t.Helper()
		reg := tools.NewRegistry()
		release := worker.registerBrowser(ctx, &job, reg)
		defer release()
		text, err := reg.Run(ctx, "browser_snapshot", nil)
		check(err)
		if !strings.Contains(text, "剩余流量 7.5 GB") || strings.Contains(text, "private-") {
			t.Fatal("expected only visible dashboard text", text)
		}
		for _, op := range []string{"browser_open", "browser_close"} {
			if _, err := reg.Run(ctx, op, nil); err == nil {
				t.Fatal("allowed manual page mutation", op)
			}
		}
	}
	readDashboard()
	check(wsjson.Write(ctx, conn, browser.Input{Kind: "frame"}))
	check(wsjson.Read(ctx, conn, &frame))
	if len(frame.Image) == 0 {
		t.Fatal("manual page closed after agent turn")
	}
	readDashboard()
	// A stale worker cannot read the live sidebar, even in the same chat.
	stale := job
	stale.Epoch++
	reg := tools.NewRegistry()
	release := worker.registerBrowser(ctx, &stale, reg)
	if _, err := reg.Run(ctx, "browser_snapshot", nil); err != ErrJobLeaseLost {
		t.Fatal("expected lease rejection", err)
	}
	release()
	var saved []byte
	check(pool.QueryRow("SELECT ciphertext FROM browser_profiles WHERE user_id=?", u.ID).Scan(&saved))
	if saved != nil {
		t.Fatal("snapshot persisted uncommitted state")
	}
	finish := func() {
		check(wsjson.Write(ctx, conn, browser.Input{Kind: "finish"}))
		var reply struct {
			Done  bool
			Error string
		}
		check(wsjson.Read(ctx, conn, &reply))
		if !reply.Done {
			t.Fatal("finish failed", reply.Error)
		}
	}
	send := func(input browser.Input) {
		t.Helper()
		input.Origin = site.URL
		check(wsjson.Write(ctx, conn, input))
		var frame browser.Frame
		check(wsjson.Read(ctx, conn, &frame))
		if len(frame.Image) == 0 {
			t.Fatal("missing frame after", input.Kind)
		}
	}
	send(browser.Input{Kind: "text", Text: "unfinished"})
	send(browser.Input{Kind: "scroll", Y: 650})
	// Ensure the wheel event has reached the renderer before handing over.
	send(browser.Input{Kind: "frame"})
	finish()
	reg = tools.NewRegistry()
	release = worker.registerBrowser(ctx, &job, reg)
	run := func(name, args string) string {
		t.Helper()
		text, err := reg.Run(ctx, "browser_"+name, []byte(args))
		check(err)
		return text
	}
	ref := func(text, label string) string {
		t.Helper()
		match := regexp.MustCompile(`\[(v\d+:e\d+)\][^\n]*` + label).FindStringSubmatch(text)
		if match == nil {
			t.Fatalf("missing %s in %s", label, text)
		}
		return match[1]
	}
	text := run("snapshot", "")
	text = run("fill", fmt.Sprintf(`{"ref":"%s","text":"edited"}`, ref(text, "answer")))
	text = run("click", fmt.Sprintf(`{"ref":"%s"}`, ref(text, "Apply")))
	if !strings.Contains(text, "unfinished edited 650") {
		t.Fatal("lost draft or scroll position", text)
	}
	run("scroll", `{"direction":"up"}`)
	release()
	send(browser.Input{Kind: "takeover"})
	readDashboard()
	finish()
	send(browser.Input{Kind: "frame"})
	conn.CloseNow()
	owner := browserOwner{u.ID, bot.ID}
	for {
		if _, ok := b.pages.Load(owner); !ok {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("sidebar was not released")
		case <-time.After(10 * time.Millisecond):
		}
	}

	// Start from a job-owned context, then keep the sidebar alive past that job.
	profile := &browserProfile{repo: b.repo, aead: aead, user: u.ID, job: &job, node: job.OwnerNode}
	session := m.Session(ctx, u.ID, profile.lease, nil, profile)
	defer session.Close()
	_, err = session.Do(ctx, "open", site.URL+"/#/dashboard", "")
	check(err)
	if !strings.Contains(string(profile.last), "signed-in") {
		t.Fatal("missing saved cookie")
	}
	b.pages.Store(owner, &livePage{session: session, profile: profile})
	conn = dial(token, bot.ID)
	frame = browser.Frame{}
	check(wsjson.Read(ctx, conn, &frame))
	if frame.Origin != site.URL || len(frame.Image) == 0 {
		t.Fatal("did not attach to active page")
	}
	check(db.Model(&job).Update("status", JobStatusDone).Error)
	finish()
	send(browser.Input{Kind: "takeover"})
	finish()
	conn.CloseNow()
}
