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

	"swift/internal/agent/browser"
	"swift/internal/agent/tools"
	"swift/internal/config"
	"swift/internal/user"
	"swift/internal/util"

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

func TestBrowserControlRejectsInvalidTokenAndEmptyBot(t *testing.T) {
	auth, dial := controlServer(t, NewBrowsing(nil, nil, nil))
	validToken, err := auth.Issue(1)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		token string
		botID int64
	}{
		{"invalid token", "invalid", 1},
		{"zero bot id", validToken, 0},
		{"negative bot id", validToken, -5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn := dial(tc.token, tc.botID)
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			if _, _, err := conn.Read(ctx); err == nil || ctx.Err() != nil {
				t.Fatalf("%s was accepted", tc.name)
			}
		})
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
	repo := NewBotRepository(db)
	profiles := NewProfileStore(repo, aead)
	m, err := browser.NewManager(ctx, rand.Text(), profiles)
	check(err)
	defer m.Close()
	b := NewBrowsing(m, repo, nil)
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
		if r.URL.Path == "/direct-close" || r.URL.Path == "/idle-close" {
			http.SetCookie(w, &http.Cookie{Name: "marker", Value: r.URL.Path[1:], Path: "/"})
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

	waitReleased := func(botID int64) {
		t.Helper()
		for {
			if !b.hasPage(browserOwner{u.ID, botID}) {
				return
			}
			select {
			case <-ctx.Done():
				t.Fatal("sidebar was not released")
			case <-time.After(10 * time.Millisecond):
			}
		}
	}

	// 未选 Bot（botId=0）直接拒绝。
	if _, _, err := dial(token, 0).Read(ctx); err == nil || ctx.Err() != nil {
		t.Fatal("zero botId accepted")
	}

	conn := dial(token, bot.ID)
	check(wsjson.Read(ctx, conn, &browser.Frame{}))
	check(wsjson.Write(ctx, conn, browser.Input{Kind: browser.InputNavigate, Text: site.URL + "/direct-close"}))
	check(wsjson.Read(ctx, conn, &browser.Frame{}))
	conn.CloseNow()
	waitReleased(bot.ID)

	conn = dial(token, bot.ID)
	var frame browser.Frame
	check(wsjson.Read(ctx, conn, &frame))
	if frame.Origin != "" {
		t.Fatal("expected blank browser")
	}
	check(wsjson.Write(ctx, conn, browser.Input{Kind: browser.InputNavigate, Text: site.URL + "/login?private-query#/dashboard"}))
	check(wsjson.Read(ctx, conn, &frame))
	if frame.Origin != site.URL || len(frame.Image) == 0 {
		t.Fatal("missing navigated frame")
	}
	// An independent chat turn should only read this live SPA, never reopen it.
	deadline := time.Now().Add(time.Minute)
	job := BotJob{BotID: bot.ID, UserID: u.ID, OwnerNode: "test", Epoch: 1, Status: JobStatusRunning, Source: SourceUser, LeaseUntil: &deadline}
	check(db.Create(&job).Error)
	worker := Worker{browsing: b}
	readDashboard := func() {
		t.Helper()
		reg := tools.NewRegistry()
		_, release := worker.registerBrowser(ctx, &job, reg)
		defer release()
		result, err := reg.Run(ctx, "browser_snapshot", nil)
		text := result.Text
		if result.ImageURL != "" {
			t.Fatal("manual snapshot leaked an image")
		}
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
	check(wsjson.Write(ctx, conn, browser.Input{Kind: browser.InputFrame}))
	check(wsjson.Read(ctx, conn, &frame))
	if len(frame.Image) == 0 {
		t.Fatal("manual page closed after agent turn")
	}
	readDashboard()
	saved, err := profiles.Load(ctx, u.ID)
	check(err)
	if !strings.Contains(string(saved), "direct-close") {
		t.Fatal("disconnect without finish lost the manual cookie")
	}
	if strings.Contains(string(saved), "signed-in") {
		t.Fatal("snapshot persisted uncommitted state")
	}
	finish := func() {
		check(wsjson.Write(ctx, conn, browser.Input{Kind: browser.InputFinish}))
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
	send(browser.Input{Kind: browser.InputText, Text: "unfinished"})
	send(browser.Input{Kind: browser.InputScroll, Y: 650})
	// Ensure the wheel event has reached the renderer before handing over.
	send(browser.Input{Kind: browser.InputFrame})
	finish()
	reg := tools.NewRegistry()
	_, release := worker.registerBrowser(ctx, &job, reg)
	run := func(name, args string) string {
		t.Helper()
		result, err := reg.Run(ctx, "browser_"+name, []byte(args))
		check(err)
		if name != "close" && !strings.HasPrefix(result.ImageURL, "data:image/jpeg;base64,") {
			t.Fatal("missing marked image", name)
		}
		return result.Text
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
	send(browser.Input{Kind: browser.InputTakeover})
	readDashboard()
	finish()
	send(browser.Input{Kind: browser.InputFrame})
	conn.CloseNow()
	owner := browserOwner{u.ID, bot.ID}
	waitReleased(bot.ID)

	// Start from a job-owned context, then keep the sidebar alive past that job.
	session, err := m.OpenTab(ctx, u.ID)
	check(err)
	defer session.Close()
	_, err = session.Do(ctx, browser.ActionOpen, site.URL+"/#/dashboard", "")
	check(err)
	saved, err = profiles.Load(ctx, u.ID)
	check(err)
	if !strings.Contains(string(saved), "signed-in") {
		t.Fatal("missing saved cookie")
	}
	b.mu.Lock()
	b.pages[owner] = &botPage{tab: session, mode: modeAgent, jobID: job.ID}
	b.mu.Unlock()
	conn = dial(token, bot.ID)
	frame = browser.Frame{}
	check(wsjson.Read(ctx, conn, &frame))
	if frame.Origin != site.URL || len(frame.Image) == 0 {
		t.Fatal("did not attach to active page")
	}
	check(db.Model(&job).Update("status", JobStatusDone).Error)
	finish()
	send(browser.Input{Kind: browser.InputTakeover})
	send(browser.Input{Kind: browser.InputNavigate, Text: site.URL + "/idle-close"})

	// 缩短本次等待，取帧不应把截止时间重新推到五分钟后。
	page := b.lockExisting(owner)
	page.idle.Reset(time.Second)
	page.mu.Unlock()
	send(browser.Input{Kind: browser.InputFrame})
	read, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	if _, _, err := conn.Read(read); err == nil || read.Err() != nil {
		t.Fatal("frame polling prevented idle disconnect")
	}
	waitReleased(bot.ID)
	saved, err = profiles.Load(ctx, u.ID)
	check(err)
	if !strings.Contains(string(saved), "idle-close") {
		t.Fatal("idle disconnect lost the manual cookie")
	}
}
