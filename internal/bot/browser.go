package bot

import (
	"context"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"gin-learn/internal/agent/browser"
	"gin-learn/internal/agent/core"
	"gin-learn/internal/agent/tools"
	"gin-learn/internal/middleware"

	"github.com/gin-gonic/gin"
	"github.com/openai/openai-go/v3"
	"github.com/redis/go-redis/v9"
)

type browserOwner struct{ user, bot int64 }

type Browsing struct {
	pages   sync.Map // browserOwner -> *livePage
	aead    cipher.AEAD
	manager *browser.Manager
	repo    *BotRepository
	redis   *redis.Client // 负责浏览器预览截图缓存
}

func NewBrowsing(manager *browser.Manager, repo *BotRepository, rdb *redis.Client, aead cipher.AEAD) *Browsing {
	return &Browsing{aead: aead, manager: manager, repo: repo, redis: rdb}
}

func frameKey(job *BotJob) string {
	return fmt.Sprintf("browser:%d:%d:%d", job.BotID, job.ID, job.Epoch)
}

// Only the authenticated owner may fetch the current running attempt's latest JPEG.
func (h *BotHandler) Preview(c *gin.Context) {
	id, idErr := strconv.ParseInt(c.Param("job"), 10, 64)
	epoch, epochErr := strconv.ParseInt(c.Param("epoch"), 10, 64)
	job := BotJob{ID: id, Epoch: epoch, BotID: middleware.BotID(c), UserID: middleware.UserID(c)}
	if idErr != nil || epochErr != nil || id <= 0 || epoch <= 0 {
		c.Status(404)
		return
	}
	ctx := c.Request.Context()
	data, err := h.browsing.redis.Get(ctx, frameKey(&job)).Bytes()
	if err != nil {
		c.Status(404)
		return
	}
	if _, err = h.browsing.repo.browserJobLease(ctx, &job, ""); err != nil {
		c.Status(404)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(200, "image/jpeg", data)
}

func isBrowserRow(row ChatHistory) bool {
	var meta struct {
		Browser bool `json:"browser"`
	}
	return len(row.Payload) > 0 && json.Unmarshal(row.Payload, &meta) == nil && meta.Browser
}

// Full snapshots live only in the current model loop. Persist a source or error summary.
func browserEvent(ce core.ChatEvent) core.ChatEvent {
	name := ce.ToolName
	if ce.Type == core.EventToolCall {
		name = ce.ToolCall.Function.Name
	}
	if !strings.HasPrefix(name, "browser_") {
		return ce
	}
	switch ce.Type {
	case core.EventToolCall:
		ce.ToolCall.Function.Arguments = "{}"
	case core.EventToolResult:
		text, id := core.ToolResultOf(ce.ToolResult)
		if _, rest, ok := strings.Cut(text, "\n"); ok && strings.HasPrefix(text, "外部网页资料") {
			url, _, _ := strings.Cut(rest, "\n")
			text = "网页来源 " + url
		}
		ce = core.NewToolResult(ce.ToolName, openai.ToolMessage(truncate(text, 256), id), ce.BotID)
	}
	ce.Browser = true
	return ce
}

func lastBrowserURL(rows []ChatHistory) string {
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		if row.Role != RoleTool || !isBrowserRow(row) {
			continue
		}
		if strings.HasPrefix(row.Content, "ERROR: 网站返回 HTTP_") {
			return ""
		}
		if url, ok := strings.CutPrefix(row.Content, "网页来源 "); ok {
			if (strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "http://")) && !strings.HasSuffix(url, "…") {
				return url
			}
			break
		}
	}
	return ""
}

type pageMode uint8

const (
	jobPage     pageMode = iota // Owned by one worker until takeover or job completion.
	manualPage                  // Sidebar controls input, agent can only read.
	sharedPage                  // Agent controls input, sidebar stays connected.
	retiredPage                 // Removed while another caller may still be waiting for the lock.
)

// The sidebar and worker serialize individual actions, never the whole conversation.
type livePage struct {
	sync.Mutex
	session *browser.Session
	profile *browserProfile
	mode    pageMode
}

// 获取或创建当前对话的浏览器界面，并加锁
func (b *Browsing) lockPage(owner browserOwner) *livePage {
	for {
		value, _ := b.pages.LoadOrStore(owner, &livePage{})
		page := value.(*livePage)
		page.Lock()
		if page.mode != retiredPage {
			return page
		}
		page.Unlock()
	}
}

// Caller holds page.Lock. Finish releasing the profile before allowing a new page.
func (b *Browsing) retirePage(owner browserOwner, page *livePage) {
	if page.session != nil {
		page.session.Close()
	}
	page.mode = retiredPage
	b.pages.Delete(owner)
}

func (b *Browsing) sidebarInstructions(owner browserOwner) string {
	if value, ok := b.pages.Load(owner); ok {
		page := value.(*livePage)
		page.Lock()
		defer page.Unlock()
		switch page.mode {
		case manualPage:
			return "用户正在手动操作本对话的侧栏。可用 browser_snapshot 查看文字，操作前请用户点击“完成并交还”。"
		case sharedPage:
			return "用户已交还当前页。继续任务时先用 browser_snapshot 获取当前控件编号，直接操作原页。除非用户要求跳转，不要重新打开或关闭网页。"
		}
	}
	return ""
}

func (w *Worker) registerBrowser(ctx context.Context, job *BotJob, reg *tools.Registry) func() {
	b := w.browsing
	node := w.coord.NodeID()
	owner := browserOwner{job.UserID, job.BotID}
	key := frameKey(job)
	seq := 0
	// Redis 中写入图片的byte, 向前端发送一个SSE事件让前端请求页面的预览图
	preview := func(image []byte) {
		short, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		if _, err := b.repo.browserJobLease(short, job, node); err != nil {
			return
		}
		if err := b.redis.Set(short, key, image, time.Minute).Err(); err != nil {
			return
		}
		seq++
		w.emitBus(core.ChatEventVO{Type: core.EventBrowserPreview, BotID: job.BotID, Payload: fmt.Sprintf("%d/%d/%d", job.ID, job.Epoch, seq), At: time.Now()})
	}
	var owned *livePage
	tools.RegisterBrowser(reg, func(call context.Context, op, value, ref string) (string, error) {
		page := b.lockPage(owner)
		defer page.Unlock()
		if page.mode != jobPage {
			if _, err := b.repo.browserJobLease(call, job, node); err != nil {
				return "", err
			}
			if page.mode == manualPage {
				if op != "snapshot" {
					return "", errors.New("用户正在接管，只能用 browser_snapshot 查看页面。操作前请用户点击“完成并交还”")
				}
				return page.session.ReadPage(call)
			}
			if op == "close" {
				page.session.Close()
				return "共享页面已关闭", nil
			}
		} else if page.session == nil {
			owned = page
			profile := &browserProfile{repo: b.repo, aead: b.aead, user: job.UserID, job: job, node: node}
			page.profile = profile
			// The sidebar can outlive this job. Cleanup below closes unclaimed sessions.
			page.session = b.manager.Session(context.Background(), job.UserID, profile.lease, func(img []byte) {
				if page.mode == jobPage {
					preview(img)
				}
			}, profile)
		} else if page != owned {
			return "", browser.ErrBusy
		}
		return page.session.Do(call, op, value, ref)
	})
	return func() { // release, Agent结束之后defer
		if owned != nil {
			owned.Lock()
			if owned.mode == jobPage {
				b.retirePage(owner, owned) // 关闭浏览器会话，停止续租，归还或者销毁沙箱容器
			}
			owned.Unlock()
		}
		if seq > 0 {
			cleanup, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			b.redis.Del(cleanup, key)
		}
	}
}
