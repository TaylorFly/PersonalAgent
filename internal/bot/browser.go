package bot

import (
	"context"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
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

// Browsing 按用户和 Bot 管理标签页，协调 Agent 和侧栏对同一页面的操作。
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

func (b *Browsing) newTab(ctx context.Context, user int64, preview func([]byte)) (*browser.Tab, error) {
	return b.manager.NewTab(ctx, user, preview, &browserProfile{repo: b.repo, aead: b.aead, user: user})
}

func frameKey(botID, jobID, epoch int64) string {
	// 同一任务重试时 Epoch 会变化，避免前端读到上一次执行的截图。
	return fmt.Sprintf("browser:%d:%d:%d", botID, jobID, epoch)
}

// Preview 由路由中间件校验 Bot 归属，按任务和执行轮次读取缓存截图。
func (h *BotHandler) Preview(c *gin.Context) {
	id, idErr := strconv.ParseInt(c.Param("job"), 10, 64)
	epoch, epochErr := strconv.ParseInt(c.Param("epoch"), 10, 64)
	if idErr != nil || epochErr != nil || id <= 0 || epoch <= 0 {
		c.Status(404)
		return
	}
	key := frameKey(middleware.BotID(c), id, epoch)
	data, err := h.browsing.redis.Get(c.Request.Context(), key).Bytes()
	if err != nil {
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

// browserEvent 只处理 Worker 已识别的浏览器工具调用和结果，清空参数并精简网页快照。
// 当前轮次的模型仍能读取完整快照。
func browserEvent(ce core.ChatEvent) core.ChatEvent {
	switch ce.Type {
	case core.EventToolCall:
		ce.ToolCall.Function.Arguments = "{}"
	case core.EventToolResult:
		text, id := core.ToolResultOf(ce.ToolResult)
		// Cut返回before, after, find, 分别是分隔符前后的string和是否找到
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
	for _, row := range slices.Backward(rows) {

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
	jobPage     pageMode = iota // 默认状态，由当前任务独占。
	manualPage                  // 用户在侧栏接管，Agent 只能读取页面。
	sharedPage                  // 用户已交还控制权，Agent 可操作，侧栏仍连接。
	retiredPage                 // 页面已移除，等待锁的调用方需重新查找。
)

// livePage 的锁只保护单次操作，用户可以在两次工具调用之间接管页面。
type livePage struct {
	sync.Mutex
	tab  *browser.Tab
	mode pageMode
	idle *time.Timer // 仅在侧栏连接期间计时，Agent 和用户共用
}

// lockPage 返回已加锁的页面，调用方负责解锁。主要是考虑到Agent正在操作的时候用户接管，需要先等Agent完成之后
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

// retirePage 只关闭当前 Bot 的标签页，调用方需持有页面锁。
func (b *Browsing) retirePage(owner browserOwner, page *livePage) {
	if page.tab != nil {
		page.tab.Close()
	}
	page.mode = retiredPage
	b.pages.Delete(owner)
}

// registerBrowser 等到首次 browser_open 才创建标签页，普通对话无需启动容器。
func (w *Worker) registerBrowser(ctx context.Context, job *BotJob, reg *tools.Registry) (string, func()) {
	b := w.browsing
	owner := browserOwner{job.UserID, job.BotID}
	var instructions string
	// 判断是否用户正在操作
	if value, ok := b.pages.Load(owner); ok {
		page := value.(*livePage)
		page.Lock()
		mode := page.mode // TODO: 跟踪mode
		page.Unlock()
		switch mode {
		case manualPage:
			instructions = "用户正在手动操作本对话的侧栏。可用 browser_snapshot 查看文字，操作前请用户点击“完成并交还”。"
		case sharedPage:
			instructions = "用户已交还当前页。继续任务时先用 browser_snapshot 获取当前控件编号，直接操作原页。除非用户要求跳转，不要重新打开或关闭网页。"
		}
	}

	key := frameKey(job.BotID, job.ID, job.Epoch)
	seq := 0
	var owned *livePage
	tools.RegisterBrowser(reg, func(call context.Context, op browser.Action, value, ref string) (tools.Result, error) {
		page := b.lockPage(owner)
		defer page.Unlock()
		// 等待页面锁期间，Worker 可能已取消任务。
		if err := call.Err(); err != nil {
			if page.tab == nil {
				b.retirePage(owner, page)
			}
			return tools.Result{}, err
		}
		switch {
		case page.mode == manualPage:
			if op != browser.ActionSnapshot {
				return tools.Result{}, errors.New("用户正在接管，只能用 browser_snapshot 查看页面。操作前请用户点击“完成并交还”")
			}
			page.idle.Reset(browserIdleTimeout)
			text, err := page.tab.ReadPage(call)
			return tools.Result{Text: text}, err
		case page.mode == sharedPage:
			page.idle.Reset(browserIdleTimeout)
			if op == browser.ActionClose {
				if err := page.tab.Close(); err != nil {
					return tools.Result{}, err
				}
				return tools.Result{Text: "共享页面已关闭"}, nil
			}
		case page.tab == nil:
			if op != browser.ActionOpen {
				b.retirePage(owner, page)
				if op == browser.ActionClose {
					return tools.Result{Text: "页面已释放"}, nil
				}
				return tools.Result{}, errors.New("请先调用 browser_open")
			}
			tab, err := b.newTab(call, job.UserID, func(image []byte) {
				if page.mode != jobPage {
					return
				}
				// Redis 只保留最新截图，SSE 通知前端通过 Preview 接口拉取图片。
				short, cancel := context.WithTimeout(ctx, time.Second)
				defer cancel()
				if err := b.redis.Set(short, key, image, time.Minute).Err(); err != nil {
					return
				}
				seq++
				w.emitBus(core.ChatEventVO{Type: core.EventBrowserPreview, BotID: job.BotID, Payload: fmt.Sprintf("%d/%d/%d", job.ID, job.Epoch, seq), At: time.Now()})
			})
			if err != nil {
				b.retirePage(owner, page)
				return tools.Result{}, err
			}
			page.tab = tab
			owned = page
		case page != owned:
			return tools.Result{}, browser.ErrBusy
		}
		slog.Info("page.Do.Paramters", "ref", ref, "op", op, "value", value)
		snapshot, err := page.tab.Do(call, op, value, ref)
		slog.Info("page.Do.Result", "content", snapshot.Text)
		result := tools.Result{Text: snapshot.Text}
		if snapshot.MarkedImage != "" {
			result.ImageURL = "data:image/jpeg;base64," + snapshot.MarkedImage
		}
		if op == browser.ActionClose {
			page.tab = nil
			b.retirePage(owner, page)
		}
		return result, err
	})
	return instructions, func() {
		if owned != nil {
			owned.Lock()
			if owned.mode == jobPage {
				b.retirePage(owner, owned)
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
