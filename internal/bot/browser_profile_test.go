package bot

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"swift/internal/agent/browser"
	"swift/internal/config"
	"swift/internal/user"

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
	store := NewProfileStore(repo, aead)
	state := json.RawMessage(`{"cookies":[{"name":"test","value":"secret"}],"origins":[]}`)
	empty := json.RawMessage(`{"cookies":[],"origins":[]}`)
	first, err := store.Load(ctx, u.ID)
	check(err)
	if first != nil {
		t.Fatal("unexpected state for new user")
	}
	check(store.Save(ctx, u.ID, state))
	var sealed []byte
	check(pool.QueryRow("SELECT ciphertext FROM browser_profiles WHERE user_id=?", u.ID).Scan(&sealed))
	if len(sealed) == 0 || bytes.Contains(sealed, []byte("secret")) {
		t.Fatal("missing or plaintext cookie")
	}
	restored, err := store.Load(ctx, u.ID)
	check(err)
	if !bytes.Equal(state, restored) {
		t.Fatal("second bot did not restore state")
	}
	check(store.Save(ctx, u.ID, empty))
	after, err := store.Load(ctx, u.ID)
	check(err)
	if !bytes.Equal(after, empty) {
		t.Fatal("logout not persisted")
	}
	first, err = store.Load(ctx, other.ID)
	check(err)
	if first != nil {
		t.Fatal("another user's cookies restored")
	}
	_, err = pool.Exec("INSERT INTO browser_profiles (user_id,ciphertext) VALUES (?,?)", other.ID, sealed)
	check(err)
	if _, err = store.Load(ctx, other.ID); err == nil {
		t.Fatal("accepted another user's ciphertext")
	}
}
