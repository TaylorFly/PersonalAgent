package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	agentbrowser "swift/internal/agent/browser"
	"swift/internal/agent/core"
	"swift/internal/agent/tools"
	"swift/internal/middleware"

	"github.com/gin-gonic/gin"
	"github.com/openai/openai-go/v3"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type Store interface {
	IsOwnedBot(ctx context.Context, botID, userID int64) bool
	LastBrowserURL(ctx context.Context, botID int64) (string, error)
}

type HistoryRow struct {
	Role    string
	Content string
	Payload json.RawMessage
}

type DBStore struct {
	db *gorm.DB
}

func NewDBStore(db *gorm.DB) *DBStore {
	return &DBStore{db: db}
}

func (s *DBStore) IsOwnedBot(ctx context.Context, botID, userID int64) bool {
	var row struct{ UserID int64 }
	err := s.db.WithContext(ctx).Table("bots").Select("user_id").Where("id = ?", botID).Take(&row).Error
	return err == nil && row.UserID == userID
}

func (s *DBStore) LastBrowserURL(ctx context.Context, botID int64) (string, error) {
	var rows []HistoryRow
	err := s.db.WithContext(ctx).
		Table("chat_history").
		Select("role, content, payload").
		Where("bot_id = ?", botID).
		Order("id desc").
		Limit(50).
		Find(&rows).Error
	if err != nil {
		return "", err
	}
	slices.Reverse(rows)
	return ExtractLastURL(rows), nil
}

type browserOwner struct{ user, bot int64 }

type pageMode uint8

const (
	modeAgent  pageMode = iota // Agent 任务独占，任务结束自动关闭
	modeManual                 // 用户在侧栏接管，Agent 只能读取页面文字
	modeShared                 // 用户已交还控制权，Agent 可操作，侧栏持续显示画面
)

// botPage 表示一个已打开的 Bot 浏览器页面。
// 锁序约定：允许持有 p.mu 时短暂获取 b.mu，禁止反向加锁。
type botPage struct {
	mu     sync.Mutex
	tab    *agentbrowser.Tab
	mode   pageMode
	jobID  int64       // modeAgent 时记录创建该页的任务 ID
	idle   *time.Timer // 仅侧栏连接期间有效，Agent 与用户操作共用
	closed bool
}

// Browsing 按 (userID, botID) 协调 Agent 和侧栏对同一页面的访问。
// pages 中只保存已创建的活跃页面，关闭后立即移除。
type Browsing struct {
	mu      sync.Mutex // 只保护 pages 映射和 mode 字段读取，绝不跨网络 I/O 持有
	pages   map[browserOwner]*botPage
	manager *agentbrowser.Manager
	store   Store
	redis   *redis.Client // 缓存浏览器预览截图
}

func NewBrowsing(manager *agentbrowser.Manager, store Store, rdb *redis.Client) *Browsing {
	return &Browsing{
		pages:   make(map[browserOwner]*botPage),
		manager: manager,
		store:   store,
		redis:   rdb,
	}
}

func frameKey(botID, jobID, epoch int64) string {
	// 同一任务重试时 Epoch 会变化，避免前端读到上一次执行的截图。
	return fmt.Sprintf("browser:%d:%d:%d", botID, jobID, epoch)
}

// Preview 由路由中间件校验 Bot 归属，按任务和执行轮次读取缓存截图。
func (b *Browsing) Preview(c *gin.Context) {
	id, idErr := strconv.ParseInt(c.Param("job"), 10, 64)
	epoch, epochErr := strconv.ParseInt(c.Param("epoch"), 10, 64)
	if idErr != nil || epochErr != nil || id <= 0 || epoch <= 0 || b.redis == nil {
		c.Status(404)
		return
	}
	key := frameKey(middleware.BotID(c), id, epoch)
	data, err := b.redis.Get(c.Request.Context(), key).Bytes()
	if err != nil {
		c.Status(404)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(200, "image/jpeg", data)
}

// IsPayload 判断一条 chat_history.payload 是否标记为浏览器事件。
func IsPayload(payload json.RawMessage) bool {
	var meta struct {
		Browser bool `json:"browser"`
	}
	return len(payload) > 0 && json.Unmarshal(payload, &meta) == nil && meta.Browser
}

// IsToolEvent 判断事件是否为浏览器工具调用或结果。
func IsToolEvent(ce core.ChatEvent) bool {
	switch ce.Type {
	case core.EventToolCall:
		return strings.HasPrefix(ce.ToolCall.Function.Name, "browser_")
	case core.EventToolResult:
		return strings.HasPrefix(ce.ToolName, "browser_")
	default:
		return false
	}
}

// RedactEvent 清空浏览器工具参数并精简网页快照，避免敏感参数或大文本进入持久历史。
func RedactEvent(ce core.ChatEvent) core.ChatEvent {
	switch ce.Type {
	case core.EventToolCall:
		ce.ToolCall.Function.Arguments = "{}"
	case core.EventToolResult:
		text, id := core.ToolResultOf(ce.ToolResult)
		if _, rest, ok := strings.Cut(text, "\n"); ok && strings.HasPrefix(text, "外部网页资料") {
			url, _, _ := strings.Cut(rest, "\n")
			text = "网页来源 " + url
		}
		ce = core.NewToolResult(ce.ToolName, openai.ToolMessage(truncateRunes(text, 256), id), ce.BotID)
	}
	ce.Browser = true
	return ce
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// ExtractLastURL 从按时间正序排列的近期历史中提取最近一次成功浏览的网址。
func ExtractLastURL(rows []HistoryRow) string {
	for _, row := range slices.Backward(rows) {
		if row.Role != "tool" || !IsPayload(row.Payload) {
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

func (b *Browsing) hasPage(owner browserOwner) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.pages[owner] != nil
}

func (b *Browsing) setModeLocked(p *botPage, mode pageMode) {
	b.mu.Lock()
	p.mode = mode
	b.mu.Unlock()
}

// lockExisting 查找并锁定已打开的页面；不存在或已关闭时返回 nil。
func (b *Browsing) lockExisting(owner browserOwner) *botPage {
	b.mu.Lock()
	p := b.pages[owner]
	b.mu.Unlock()
	if p == nil {
		return nil
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	return p
}

// openAndLock 创建新标签页并登记到 pages，返回已加锁的页面。
func (b *Browsing) openAndLock(ctx context.Context, owner browserOwner, mode pageMode, jobID int64) (*botPage, error) {
	tab, err := b.manager.OpenTab(ctx, owner.user)
	if err != nil {
		return nil, err
	}
	p := &botPage{tab: tab, mode: mode, jobID: jobID}
	p.mu.Lock()

	b.mu.Lock()
	if b.pages[owner] != nil {
		b.mu.Unlock()
		p.mu.Unlock()
		_ = tab.Close()
		return nil, agentbrowser.ErrBusy
	}
	if b.pages == nil {
		b.pages = make(map[browserOwner]*botPage)
	}
	b.pages[owner] = p
	b.mu.Unlock()
	return p, nil
}

// closePageLocked 从 pages 移除页面并关闭标签页，调用方需持有 p.mu。
func (b *Browsing) closePageLocked(owner browserOwner, p *botPage) error {
	if p.closed {
		return nil
	}
	p.closed = true

	b.mu.Lock()
	if b.pages[owner] == p {
		delete(b.pages, owner)
	}
	b.mu.Unlock()

	if p.tab != nil {
		return p.tab.Close()
	}
	return nil
}

func (b *Browsing) sidebarHint(owner browserOwner) string {
	b.mu.Lock()
	p := b.pages[owner]
	var mode pageMode
	has := p != nil
	if has {
		mode = p.mode
	}
	b.mu.Unlock()
	if !has {
		return ""
	}
	switch mode {
	case modeManual:
		return "用户正在手动操作本对话的侧栏。可用 browser_snapshot 查看文字，操作前请用户点击“完成并交还”。"
	case modeShared:
		return "用户已交还当前页。继续任务时先用 browser_snapshot 获取当前控件编号，直接操作原页。除非用户要求跳转，不要重新打开或关闭网页。"
	default:
		return ""
	}
}

func (b *Browsing) agentAction(ctx context.Context, owner browserOwner, jobID int64, op agentbrowser.Action, value, ref string) (tools.Result, []byte, error) {
	if err := ctx.Err(); err != nil {
		return tools.Result{}, nil, err
	}

	p := b.lockExisting(owner)
	created := false
	if p == nil {
		if op == agentbrowser.ActionClose {
			return tools.Result{Text: "页面已释放"}, nil, nil
		}
		if op != agentbrowser.ActionOpen {
			return tools.Result{}, nil, errors.New("请先调用 browser_open")
		}
		var err error
		p, err = b.openAndLock(ctx, owner, modeAgent, jobID)
		if err != nil {
			return tools.Result{}, nil, err
		}
		created = true
	}
	defer p.mu.Unlock()

	if err := ctx.Err(); err != nil {
		if created {
			_ = b.closePageLocked(owner, p)
		}
		return tools.Result{}, nil, err
	}

	switch p.mode {
	case modeManual:
		if op != agentbrowser.ActionSnapshot {
			return tools.Result{}, nil, errors.New("用户正在接管，只能用 browser_snapshot 查看页面。操作前请用户点击“完成并交还”")
		}
		p.idle.Reset(browserIdleTimeout)
		text, err := p.tab.ReadPage(ctx)
		return tools.Result{Text: text}, nil, err

	case modeShared:
		p.idle.Reset(browserIdleTimeout)
		if op == agentbrowser.ActionClose {
			if err := p.tab.Close(); err != nil {
				return tools.Result{}, nil, err
			}
			return tools.Result{Text: "共享页面已关闭"}, nil, nil
		}

	case modeAgent:
		if p.jobID != jobID {
			return tools.Result{}, nil, agentbrowser.ErrBusy
		}
		if op == agentbrowser.ActionClose {
			if err := b.closePageLocked(owner, p); err != nil {
				return tools.Result{}, nil, err
			}
			return tools.Result{Text: "页面已释放"}, nil, nil
		}
	}

	snap, err := p.tab.Do(ctx, op, value, ref)
	if p.mode == modeAgent && !p.tab.Active() {
		_ = b.closePageLocked(owner, p)
	}
	res := tools.Result{Text: snap.Text}
	if snap.MarkedImage != "" {
		res.ImageURL = "data:image/jpeg;base64," + snap.MarkedImage
	}
	var preview []byte
	if err == nil && p.mode == modeAgent {
		preview = snap.PreviewImage
	}
	return res, preview, err
}

func (b *Browsing) releaseJob(owner browserOwner, jobID int64) {
	p := b.lockExisting(owner)
	if p == nil {
		return
	}
	defer p.mu.Unlock()
	if p.mode == modeAgent && p.jobID == jobID {
		_ = b.closePageLocked(owner, p)
	}
}

func (b *Browsing) savePreview(ctx context.Context, key string, image []byte) bool {
	if b.redis == nil {
		return false
	}
	short, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	return b.redis.Set(short, key, image, time.Minute).Err() == nil
}

// RegisterTools 注册延迟申请的浏览器工具；首次 browser_open 才创建标签页，普通对话无需启动容器。
func (b *Browsing) RegisterTools(ctx context.Context, userID, botID, jobID, epoch int64, reg *tools.Registry, emit func(core.ChatEventVO)) (string, func()) {
	owner := browserOwner{user: userID, bot: botID}
	key := frameKey(botID, jobID, epoch)
	seq := 0

	tools.RegisterBrowser(reg, func(call context.Context, op agentbrowser.Action, value, ref string) (tools.Result, error) {
		res, preview, err := b.agentAction(call, owner, jobID, op, value, ref)
		if err == nil && len(preview) > 0 && b.savePreview(ctx, key, preview) {
			seq++
			if emit != nil {
				emit(core.ChatEventVO{
					Type:    core.EventBrowserPreview,
					BotID:   botID,
					Payload: fmt.Sprintf("%d/%d/%d", jobID, epoch, seq),
					At:      time.Now(),
				})
			}
		}
		return res, err
	})

	release := func() {
		b.releaseJob(owner, jobID)
		if seq > 0 && b.redis != nil {
			cleanup, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			b.redis.Del(cleanup, key)
		}
	}
	return b.sidebarHint(owner), release
}
