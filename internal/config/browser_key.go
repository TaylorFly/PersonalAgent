package config

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// All workers sharing a database must use the same key. A single-node install
// can keep a separate key outside the sandbox workspaces.
func BrowserStateCipher() (cipher.AEAD, error) {
	return browserStateCipher(os.Getenv("BROWSER_STATE_KEY"), "data/browser-state.key")
}

func browserStateCipher(encoded, path string) (cipher.AEAD, error) {
	var key []byte
	var err error
	if encoded != "" {
		key, err = base64.StdEncoding.DecodeString(encoded)
		if err != nil || len(key) != 32 {
			return nil, errors.New("BROWSER_STATE_KEY 需要 Base64 编码的 32 字节密钥")
		}
	} else {
		key, err = localBrowserKey(path)
		if err != nil {
			return nil, err
		}
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func localBrowserKey(path string) ([]byte, error) {
	dir := filepath.Dir(path)
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		if err = os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
		// Publish a complete 0600 file without overwriting a concurrent creator.
		f, err := os.CreateTemp(dir, ".browser-key-*")
		if err != nil {
			return nil, err
		}
		defer os.Remove(f.Name())
		key := make([]byte, 32)
		rand.Read(key)
		_, err = f.Write(key)
		if closeErr := f.Close(); err != nil {
			return nil, err
		} else if closeErr != nil {
			return nil, closeErr
		}
		if err = os.Link(f.Name(), path); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() != 32 || int(info.Sys().(*syscall.Stat_t).Uid) != os.Getuid() {
		return nil, errors.New("浏览器本地密钥应为仅属主可读写的 32 字节文件")
	}
	return os.ReadFile(path)
}
