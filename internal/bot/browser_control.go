package bot

import (
	"context"
	"errors"
	"time"

	"gin-learn/internal/agent/browser"
	"gin-learn/internal/util"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/gin-gonic/gin"
)

const browserIdleTimeout = 5 * time.Minute

// BrowserControl 从首条 WebSocket 消息读取 JWT，避免凭证出现在 URL 和访问日志中。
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
		user, err := auth.Verify(hello.Token)
		b := h.browsing
		if err != nil || (hello.BotID != 0 && !b.repo.IsOwnedBot(helloCtx, hello.BotID, user)) {
			return
		}
		if err := b.control(ctx, conn, user, hello.BotID); err != nil {
			_ = wsjson.Write(ctx, conn, map[string]string{"error": err.Error()})
			return
		}
	}
}

func (b *Browsing) control(ctx context.Context, conn *websocket.Conn, user, botID int64) error {
	owner := browserOwner{user, botID}
	page := b.lockPage(owner)
	if page.mode != jobPage {
		page.Unlock()
		return browser.ErrBusy
	}
	// 初始化浏览器界面,默认是获取截图
	// 先从历史消息中读取最后一个url并访问，然后才开始读取用户的输入
	input := browser.Input{Kind: browser.InputFrame}
	if page.tab == nil || !page.tab.Active() {
		if botID != 0 {
			rows, err := b.repo.ListHistory(ctx, botID, 50)
			if err != nil {
				b.retirePage(owner, page)
				page.Unlock()
				return errors.New("读取最近浏览记录失败")
			}
			if url := lastBrowserURL(rows); url != "" {
				input = browser.Input{Kind: browser.InputNavigate, Text: url}
			}
		}
		if page.tab != nil {
			page.tab.Close()
		}
		tab, err := b.newTab(ctx, user, nil)
		if err != nil {
			b.retirePage(owner, page)
			page.Unlock()
			return err
		}
		page.tab = tab
	}
	// 只取消 WebSocket 读写，避免空闲到期打断正在取帧的浏览器请求。
	wsCtx, cancel := context.WithCancel(ctx)
	page.idle = time.AfterFunc(browserIdleTimeout, cancel)
	page.mode = manualPage
	page.Unlock()
	defer func() {
		page.Lock()
		defer page.Unlock()
		page.idle.Stop()
		cancel()
		b.retirePage(owner, page)
	}()

	for {
		reply, err := page.control(ctx, input)
		if err != nil {
			return err
		}
		if err = wsjson.Write(wsCtx, conn, reply); err != nil {
			return err
		}
		input = browser.Input{}
		if err := wsjson.Read(wsCtx, conn, &input); err != nil {
			return err
		}
	}
}

func (p *livePage) control(ctx context.Context, input browser.Input) (any, error) {
	p.Lock()
	defer p.Unlock()
	// 前端会自动取帧，即使用户和 Agent 都没有操作。
	if input.Kind != browser.InputFrame {
		p.idle.Reset(browserIdleTimeout)
	}
	if input.Kind == browser.InputTakeover {
		p.mode = manualPage
		input = browser.Input{Kind: browser.InputFrame}
	}
	if p.mode != manualPage && input.Kind != browser.InputFrame {
		return nil, errors.New("请先重新接管浏览器")
	}
	frame, err := p.tab.Control(ctx, input)
	if err != nil {
		return nil, err
	}
	if input.Kind == browser.InputFinish {
		p.mode = sharedPage
		return map[string]bool{"done": true}, nil
	}
	return frame, nil
}
