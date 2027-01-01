package bot

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"swift/internal/agent/browser"
	"swift/internal/util"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/gin-gonic/gin"
)

const browserIdleTimeout = 5 * time.Minute

// BrowserControl 从首条 WebSocket 消息读取 JWT 和 Bot ID，避免凭证出现在 URL 和访问日志中。
func (h *BotHandler) BrowserControl(auth *util.Manager) gin.HandlerFunc {
	return func(c *gin.Context) {
		conn, err := websocket.Accept(c.Writer, c.Request, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		conn.SetReadLimit(8192)

		ctx := c.Request.Context()
		helloCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()

		var hello struct {
			Token string
			BotID int64 `json:"botId,string"`
		}
		if wsjson.Read(helloCtx, conn, &hello) != nil {
			return
		}
		userID, err := auth.Verify(hello.Token)
		if err != nil || hello.BotID <= 0 || !h.browsing.repo.IsOwnedBot(helloCtx, hello.BotID, userID) {
			return
		}
		if err := h.browsing.serveSidebar(ctx, conn, browserOwner{user: userID, bot: hello.BotID}); err != nil {
			_ = wsjson.Write(ctx, conn, map[string]string{"error": err.Error()})
		}
	}
}

func (b *Browsing) serveSidebar(ctx context.Context, conn *websocket.Conn, owner browserOwner) error {
	// 只取消 WebSocket 读写，避免空闲到期打断正在执行的浏览器请求。
	wsCtx, wsCancel := context.WithCancel(ctx)
	defer wsCancel()

	p, input, err := b.attachSidebar(ctx, owner, wsCancel)
	if err != nil {
		return err
	}
	defer b.detachSidebar(owner, p, wsCancel)

	for {
		reply, err := b.handleSidebarInput(ctx, p, input)
		if err != nil {
			return err
		}
		if err := wsjson.Write(wsCtx, conn, reply); err != nil {
			return err
		}
		input = browser.Input{}
		if err := wsjson.Read(wsCtx, conn, &input); err != nil {
			return err
		}
	}
}

// attachSidebar 接管当前 Bot 的活跃页面；无活跃页面时按需开新页并恢复最近浏览地址。
func (b *Browsing) attachSidebar(ctx context.Context, owner browserOwner, onIdle func()) (*botPage, browser.Input, error) {
	if p := b.lockExisting(owner); p != nil {
		if p.mode != modeAgent {
			p.mu.Unlock()
			return nil, browser.Input{}, browser.ErrBusy
		}
		if p.tab.Active() {
			p.idle = time.AfterFunc(browserIdleTimeout, onIdle)
			b.setModeLocked(p, modeManual)
			p.mu.Unlock()
			return p, browser.Input{Kind: browser.InputFrame}, nil
		}
		_ = b.closePageLocked(owner, p)
		p.mu.Unlock()
	}

	first := browser.Input{Kind: browser.InputFrame}
	rows, err := b.repo.ListHistory(ctx, owner.bot, 50)
	if err != nil {
		return nil, browser.Input{}, errors.New("读取最近浏览记录失败")
	}
	if url := lastBrowserURL(rows); url != "" {
		first = browser.Input{Kind: browser.InputNavigate, Text: url}
	}

	p, err := b.openAndLock(ctx, owner, modeManual, 0)
	if err != nil {
		return nil, browser.Input{}, err
	}
	p.idle = time.AfterFunc(browserIdleTimeout, onIdle)
	p.mu.Unlock()
	return p, first, nil
}

// detachSidebar 在侧栏断开或空闲超时后显式保存网站状态，再关闭并移除页面。
func (b *Browsing) detachSidebar(owner browserOwner, p *botPage, cancelWS func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.idle != nil {
		p.idle.Stop()
	}
	cancelWS()

	if p.tab.Active() {
		saveCtx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		warning, err := p.tab.SaveState(saveCtx)
		cancel()
		if err != nil || warning != "" {
			slog.Warn("关闭侧栏时未能保存网站状态", "err", err, "warning", warning)
		}
	}
	_ = b.closePageLocked(owner, p)
}

func (b *Browsing) handleSidebarInput(ctx context.Context, p *botPage, input browser.Input) (any, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	// 前端会自动轮询取帧，只有真实交互才延长空闲超时。
	if input.Kind != browser.InputFrame {
		p.idle.Reset(browserIdleTimeout)
	}

	switch input.Kind {
	case browser.InputTakeover:
		b.setModeLocked(p, modeManual)
		return p.tab.Manual(ctx, browser.Input{Kind: browser.InputFrame})

	case browser.InputFinish:
		if p.mode != modeManual {
			return nil, errors.New("请先重新接管浏览器")
		}
		if err := p.tab.ClearRefs(ctx); err != nil {
			return nil, err
		}
		saveCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		warning, err := p.tab.SaveState(saveCtx)
		cancel()
		if err != nil || warning != "" {
			return nil, errors.New("交还浏览器时保存网站状态失败")
		}
		b.setModeLocked(p, modeShared)
		return map[string]bool{"done": true}, nil

	case browser.InputFrame:
		return p.tab.Manual(ctx, input)

	default:
		if p.mode != modeManual {
			return nil, errors.New("请先重新接管浏览器")
		}
		return p.tab.Manual(ctx, input)
	}
}
