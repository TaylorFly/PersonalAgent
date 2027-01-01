// Package browser 协调用户级云端浏览器会话、预览截图、侧栏人工接管与网站状态加密存储。
package browser

import (
	"context"
	"crypto/cipher"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	agentbrowser "swift/internal/agent/browser"

	"gorm.io/gorm"
)

// ProfileStore 无状态地按用户读写加密后的浏览器网站状态，供 agent/browser.Manager 复用。
type ProfileStore struct {
	db   *gorm.DB
	aead cipher.AEAD
}

func NewProfileStore(db *gorm.DB, aead cipher.AEAD) *ProfileStore {
	return &ProfileStore{db: db, aead: aead}
}

func profileAAD(userID int64) []byte {
	return fmt.Appendf(nil, "browser-profile/v1/%d", userID)
}

func (s *ProfileStore) Load(ctx context.Context, userID int64) (json.RawMessage, error) {
	var sealed []byte
	err := s.db.WithContext(ctx).
		Table("browser_profiles").
		Select("ciphertext").
		Where("user_id = ?", userID).
		Row().
		Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && sealed == nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	data, err := s.aead.Open(nil, nil, sealed, profileAAD(userID))
	if err != nil || !validBrowserState(data) {
		return nil, errors.New("无法恢复浏览器状态，请检查密钥和存储")
	}
	return data, nil
}

func (s *ProfileStore) Save(ctx context.Context, userID int64, data json.RawMessage) error {
	if !validBrowserState(data) {
		return errors.New("无效的浏览器状态")
	}
	sealed := s.aead.Seal(nil, nil, data, profileAAD(userID))
	return s.db.WithContext(ctx).Exec(
		`INSERT INTO browser_profiles (user_id, ciphertext) VALUES (?, ?) ON DUPLICATE KEY UPDATE ciphertext = ?`,
		userID, sealed, sealed,
	).Error
}

func validBrowserState(data json.RawMessage) bool {
	var state struct {
		Cookies []json.RawMessage `json:"cookies"`
		Origins []json.RawMessage `json:"origins"`
	}
	return len(data) <= agentbrowser.MaxStateBytes &&
		json.Unmarshal(data, &state) == nil &&
		state.Cookies != nil &&
		state.Origins != nil
}
