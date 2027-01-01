package config

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestBrowserStateKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "key")
	first, err := browserStateCipher("", path)
	if err != nil {
		t.Fatal(err)
	}
	sealed := first.Seal(nil, nil, []byte("secret"), []byte("user1"))

	next, err := browserStateCipher("", path)
	if err != nil {
		t.Fatal(err)
	}
	if data, err := next.Open(nil, nil, sealed, []byte("user1")); err != nil || !bytes.Equal(data, []byte("secret")) {
		t.Fatal("key did not survive restart")
	}
	if _, err := next.Open(nil, nil, sealed, []byte("user2")); err == nil {
		t.Fatal("accepted wrong user")
	}
	if _, err := browserStateCipher("bad", path); err == nil {
		t.Fatal("fell back to local key")
	}
	if err := os.WriteFile(path, []byte("short"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := browserStateCipher("", path); err == nil {
		t.Fatal("accepted invalid key length")
	}
}
