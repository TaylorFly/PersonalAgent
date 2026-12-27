package bot

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"gin-learn/internal/agent/browser"
	"gin-learn/internal/config"
	"gin-learn/internal/user"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestBrowserStateValidation(t *testing.T) {
	for _, raw := range []string{"null", "{}", `{"cookies":[],"origins":null}`, `{"cookies":[],"origins":[]}` + strings.Repeat(" ", browser.MaxStateBytes)} {
		if validBrowserState([]byte(raw)) {
			t.Fatal("accepted invalid browser state")
		}
	}
	if !validBrowserState([]byte(`{"cookies":[],"origins":[]}`)) {
		t.Fatal("empty state is valid after logout")
	}
}

// Run only on a migrated disposable MySQL test database.
func TestBrowserProfileMySQL(t *testing.T) {
	dsn := os.Getenv("BROWSER_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("set BROWSER_TEST_MYSQL_DSN to a migrated MySQL test database")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db, err := gorm.Open(mysql.Open(dsn))
	check(err)
	pool, err := db.DB()
	check(err)
	defer pool.Close()
	repo := NewBotRepository(db)
	ctx := t.Context()
	key := make([]byte, 32)
	rand.Read(key)
	t.Setenv("BROWSER_STATE_KEY", base64.StdEncoding.EncodeToString(key))
	aead, err := config.BrowserStateCipher()
	check(err)
	u := user.User{Account: rand.Text(), Password: "test"}
	other := user.User{Account: rand.Text(), Password: "test"}
	check(db.Create(&u).Error)
	defer db.Delete(&u)
	check(db.Create(&other).Error)
	defer db.Delete(&other)
	makeProfile := func(uid int64, node string) *browserProfile {
		bot := Bot{UserID: uid, Name: rand.Text()}
		check(db.Create(&bot).Error)
		deadline := time.Now().Add(time.Minute)
		job := BotJob{BotID: bot.ID, UserID: uid, OwnerNode: node, Status: JobStatusRunning, Epoch: 1, LeaseUntil: &deadline, Source: SourceUser}
		check(db.Create(&job).Error)
		return &browserProfile{repo: repo, aead: aead, user: uid, job: &job, node: node}
	}
	a, b, c := makeProfile(u.ID, "one"), makeProfile(u.ID, "two"), makeProfile(other.ID, "two")
	state := json.RawMessage(`{"cookies":[{"name":"test","value":"secret"}],"origins":[]}`)
	empty := json.RawMessage(`{"cookies":[],"origins":[]}`)
	_, err = a.Acquire(ctx, "a")
	check(err)
	check(a.Save(ctx, state))
	_, err = a.lease(ctx)
	check(err)
	_, err = repo.browserJobLease(ctx, a.job, "")
	check(err)
	if _, err = repo.browserJobLease(ctx, a.job, "wrong-node"); !errors.Is(err, ErrJobLeaseLost) {
		t.Fatal("accepted another worker's lease", err)
	}
	if _, err = b.Acquire(ctx, "b"); !errors.Is(err, browser.ErrBusy) {
		t.Fatal("concurrent profile acquired", err)
	}
	var sealed []byte
	check(pool.QueryRow("SELECT ciphertext FROM browser_profiles WHERE user_id=?", u.ID).Scan(&sealed))
	if len(sealed) == 0 || bytes.Contains(sealed, []byte("secret")) {
		t.Fatal("missing or plaintext cookie")
	}
	first, err := c.Acquire(ctx, "c")
	check(err)
	if first != nil {
		t.Fatal("another user's cookies restored")
	}
	check(c.Release(ctx))
	_, err = pool.Exec("UPDATE browser_profiles SET ciphertext=? WHERE user_id=?", sealed, other.ID)
	check(err)
	if _, err = c.Acquire(ctx, "c2"); err == nil {
		t.Fatal("accepted another user's ciphertext")
	}
	var occupied bool
	check(pool.QueryRow("SELECT token IS NOT NULL FROM browser_profiles WHERE user_id=?", other.ID).Scan(&occupied))
	if occupied {
		t.Fatal("failed restore retained the profile lease")
	}
	check(a.Release(ctx))
	restored, err := b.Acquire(ctx, "b")
	check(err)
	if !bytes.Equal(state, restored) {
		t.Fatal("second bot did not restore state")
	}
	_, err = pool.Exec("UPDATE bot_jobs SET epoch=epoch+1 WHERE id=?", b.job.ID)
	check(err)
	if _, err = b.lease(ctx); !errors.Is(err, ErrJobLeaseLost) {
		t.Fatal("accepted stale job epoch", err)
	}
	restored, err = a.Acquire(ctx, "new")
	check(err)
	if !bytes.Equal(state, restored) {
		t.Fatal("state lost on takeover")
	}
	if err = b.Save(ctx, empty); !errors.Is(err, ErrJobLeaseLost) {
		t.Fatal("stale job write", err)
	}
	check(b.Release(ctx))
	check(a.Save(ctx, empty))
	check(a.Release(ctx))
	after, err := a.Acquire(ctx, "final")
	check(err)
	if !bytes.Equal(after, empty) {
		t.Fatal("expected empty website state after logout")
	}
	check(a.Save(ctx, state))
	check(a.Release(ctx))
	manual := &browserProfile{repo: repo, aead: aead, user: u.ID}
	_, err = manual.Acquire(ctx, "manual")
	check(err)
	manual.manualUntil = time.Now().Add(30 * time.Second)
	_, err = pool.Exec("UPDATE browser_profiles SET manual_until=? WHERE user_id=?", manual.manualUntil, u.ID)
	check(err)
	renewed, err := manual.lease(ctx)
	check(err)
	if time.Until(renewed) < 2*time.Minute {
		t.Fatal("manual lease not extended")
	}
	if _, err = a.Acquire(ctx, "blocked"); !errors.Is(err, browser.ErrBusy) {
		t.Fatal("agent displaced manual browser", err)
	}
	if a.token != "blocked" {
		t.Fatal("failed acquire kept the previous token")
	}
	check(a.Release(ctx))
	check(manual.Save(ctx, empty))
	_, err = pool.Exec("UPDATE browser_profiles SET manual_until=NOW()-INTERVAL 1 SECOND WHERE user_id=?", u.ID)
	check(err)
	manual.manualUntil = time.Now()
	if _, err = manual.lease(ctx); !errors.Is(err, ErrJobLeaseLost) {
		t.Fatal("renewed expired manual lease", err)
	}
	_, err = a.Acquire(ctx, "after-timeout")
	check(err)
	if err = manual.Save(ctx, state); !errors.Is(err, ErrJobLeaseLost) {
		t.Fatal("expired manual write", err)
	}
	if _, err = manual.Acquire(ctx, "blocked"); !errors.Is(err, browser.ErrBusy) {
		t.Fatal("manual browser displaced agent", err)
	}
	check(a.Release(ctx))

	// Simulate different workers racing to open two Bots for the same user.
	d := makeProfile(u.ID, "three")
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, p := range []*browserProfile{a, d} {
		go func() {
			<-start
			_, err := p.Acquire(ctx, p.node)
			results <- err
		}()
	}
	close(start)
	x, y := <-results, <-results
	if !(x == nil && errors.Is(y, browser.ErrBusy) || y == nil && errors.Is(x, browser.ErrBusy)) {
		t.Fatalf("expected exactly one live owner, got %v, %v", x, y)
	}
	check(a.Release(ctx))
	check(d.Release(ctx))
}
