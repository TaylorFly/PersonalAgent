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

// Keep the JWT out of the WebSocket URL and access logs.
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
	input := browser.Input{Kind: "frame"}
	if page.session != nil && page.session.Active() {
		if err := page.profile.takeOver(ctx); err != nil {
			page.Unlock()
			return err
		}
	} else {
		if botID != 0 {
			rows, err := b.repo.ListHistory(ctx, botID, 50)
			if err != nil {
				b.retirePage(owner, page)
				page.Unlock()
				return errors.New("读取最近浏览记录失败")
			}
			if url := lastBrowserURL(rows); url != "" {
				input = browser.Input{Kind: "navigate", Text: url}
			}
		}
		if page.session != nil {
			page.session.Close()
		}
		page.profile = &browserProfile{repo: b.repo, aead: b.aead, user: user}
		page.session = b.manager.Session(ctx, user, page.profile.lease, nil, page.profile)
	}
	page.mode = manualPage
	page.Unlock()
	defer func() {
		page.Lock()
		defer page.Unlock()
		b.retirePage(owner, page)
	}()

	for {
		reply, err := page.control(ctx, input)
		if err != nil {
			return err
		}
		if err = wsjson.Write(ctx, conn, reply); err != nil {
			return err
		}
		input = browser.Input{}
		read, cancel := context.WithTimeout(ctx, 3*time.Minute)
		err = wsjson.Read(read, conn, &input)
		cancel()
		if err != nil {
			return err
		}
	}
}

func (p *livePage) control(ctx context.Context, input browser.Input) (any, error) {
	p.Lock()
	defer p.Unlock()
	if input.Kind == "takeover" {
		p.mode = manualPage
		input = browser.Input{Kind: "frame"}
	}
	if p.mode != manualPage && input.Kind != "frame" {
		return nil, errors.New("请先重新接管浏览器")
	}
	frame, err := p.session.Control(ctx, input)
	if err != nil {
		return nil, err
	}
	if input.Kind == "finish" {
		p.mode = sharedPage
		return map[string]bool{"done": true}, nil
	}
	return frame, nil
}
