package bot

import (
	"bytes"
	"context"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"gin-learn/internal/agent/browser"
)

const manualLeaseDuration = 3 * time.Minute

// A profile is held by a running job or a time-limited manual connection.
type browserProfile struct {
	repo        *BotRepository
	aead        cipher.AEAD
	user        int64
	leaseMu     sync.Mutex
	manualUntil time.Time
	token       string
	job         *BotJob
	node        string
	last        json.RawMessage
}

func (p *browserProfile) aad() []byte {
	return []byte(fmt.Sprintf("browser-profile/v1/%d", p.user))
}

func (p *browserProfile) Acquire(ctx context.Context, token string) (json.RawMessage, error) {
	// Session 在获取失败后也会调用 Release，清理时只能使用本次 token。
	p.token = token
	var state json.RawMessage
	restore := func(sealed []byte) error {
		if sealed == nil {
			return nil
		}
		data, err := p.aead.Open(nil, nil, sealed, p.aad())
		if err != nil || !validBrowserState(data) {
			return errors.New("无法恢复浏览器状态，请检查密钥和存储")
		}
		state = data
		return nil
	}
	until, err := p.repo.acquireBrowserProfile(ctx, p.user, p.token, p.job, p.node, restore)
	if err != nil {
		return nil, err
	}
	p.manualUntil, p.last = until, state
	return state, nil
}

// Transfer the live context's token before its original job can finish.
func (p *browserProfile) takeOver(ctx context.Context) error {
	p.leaseMu.Lock()
	defer p.leaseMu.Unlock()
	until := time.Now().Add(manualLeaseDuration)
	if err := p.repo.takeOverBrowserProfile(ctx, p.user, p.token, p.job, p.node, until); err != nil {
		return err
	}
	p.job, p.manualUntil = nil, until
	return nil
}

// Session checks the lease on every frame and on its renewal ticker.
func (p *browserProfile) lease(ctx context.Context) (time.Time, error) {
	p.leaseMu.Lock()
	defer p.leaseMu.Unlock()
	if p.job != nil {
		return p.repo.browserJobLease(ctx, p.job, p.node)
	}
	if time.Until(p.manualUntil) > time.Minute {
		return p.manualUntil, nil
	}
	until := time.Now().Add(manualLeaseDuration)
	if err := p.repo.renewBrowserProfile(ctx, p.user, p.token, until); err != nil {
		return time.Time{}, err
	}
	p.manualUntil = until
	return until, nil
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
	if err := p.repo.saveBrowserProfile(ctx, p.user, p.token, p.job, p.node, sealed); err != nil {
		return err
	}
	p.last = data
	return nil
}

func (p *browserProfile) Release(ctx context.Context) error {
	p.last = nil
	return p.repo.releaseBrowserProfile(ctx, p.user, p.token)
}
