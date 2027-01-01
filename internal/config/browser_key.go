package config

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
)

// BrowserStateCipher 返回用于加密用户浏览器状态的 AES-256-GCM 实例。
// 多节点共享数据库时应配置相同的 BROWSER_STATE_KEY；单机留空则自动生成本地密钥。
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
	key, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return nil, err
		}
		key = make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, key, 0600); err != nil {
			return nil, err
		}
		return key, nil
	}
	if err != nil {
		return nil, err
	}
	if len(key) != 32 {
		return nil, errors.New("浏览器本地密钥必须为 32 字节")
	}
	return key, nil
}
