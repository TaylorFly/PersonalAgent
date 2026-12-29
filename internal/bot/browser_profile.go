package bot

import (
	"bytes"
	"context"
	"crypto/cipher"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"gin-learn/internal/agent/browser"
)

// One instance per active BrowserContext. Its tabs share the last saved state.
type browserProfile struct {
	repo *BotRepository
	aead cipher.AEAD
	user int64
	last json.RawMessage
}

func (p *browserProfile) aad() []byte {
	return []byte(fmt.Sprintf("browser-profile/v1/%d", p.user))
}

func (p *browserProfile) Load(ctx context.Context) (json.RawMessage, error) {
	var sealed []byte
	err := p.repo.db.WithContext(ctx).Table("browser_profiles").Select("ciphertext").Where("user_id = ?", p.user).Row().Scan(&sealed)
	p.last = nil
	if errors.Is(err, sql.ErrNoRows) || (err == nil && sealed == nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	data, err := p.aead.Open(nil, nil, sealed, p.aad())
	if err != nil || !validBrowserState(data) {
		return nil, errors.New("无法恢复浏览器状态，请检查密钥和存储")
	}
	p.last = data
	return data, nil
}

func validBrowserState(data json.RawMessage) bool {
	var state struct {
		Cookies []json.RawMessage `json:"cookies"`
		Origins []json.RawMessage `json:"origins"`
	}
	return len(data) <= browser.MaxStateBytes && json.Unmarshal(data, &state) == nil && state.Cookies != nil && state.Origins != nil
}

func (p *browserProfile) Save(ctx context.Context, data json.RawMessage) error {
	if len(data) > 0 && bytes.Equal(p.last, data) {
		return nil
	}
	if !validBrowserState(data) {
		return errors.New("无效的浏览器状态")
	}
	sealed := p.aead.Seal(nil, nil, data, p.aad())
	err := p.repo.db.WithContext(ctx).Exec(`INSERT INTO browser_profiles (user_id, ciphertext)
        VALUES (?, ?) ON DUPLICATE KEY UPDATE ciphertext = ?`, p.user, sealed, sealed).Error
	if err == nil {
		p.last = data
	}
	return err
}
