package browser

import (
	"context"
	"errors"
	"log/slog"
	"sync"
)

type instance interface {
	start(context.Context) error
	call(context.Context, command) (response, error)
	remove() error
}

// ErrBusy 表示当前无法取得浏览器资源或页面控制权。
var ErrBusy = errors.New("BROWSER_BUSY：浏览器繁忙，请稍后再试，本轮不要重试")

// Manager 让同一用户的标签页共享一个浏览器容器。最后一个标签页释放后立即销毁容器。
type Manager struct {
	newInstance func() instance

	mu             sync.Mutex // 保护会话表和引用计数，启动和删除容器时不持有此锁
	sessionsByUser map[int64]*userSession
	stop           chan struct{}  // 关闭后拒绝新申请，并通知现有标签页退出
	sessions       sync.WaitGroup // 停机时等待所有标签页释放容器
}

func newManager() *Manager {
	return &Manager{
		sessionsByUser: make(map[int64]*userSession),
		stop:           make(chan struct{}),
	}
}

// NewTab 为 userID 创建独立页面，同一用户的标签页共享首个会话加载的 profile。
// ctx 只控制创建过程，便于侧栏接管后继续使用页面。调用方负责 Close。
// preview 接收 Agent 操作后的 JPEG 截图，preview 和 profile 均可为 nil。
func (m *Manager) NewTab(ctx context.Context, userID int64, preview func([]byte), profile Profile) (*Tab, error) {
	m.mu.Lock()
	select {
	case <-m.stop:
		m.mu.Unlock()
		return nil, ErrBusy
	case <-ctx.Done():
		m.mu.Unlock()
		return nil, ctx.Err()
	default:
	}

	u := m.sessionsByUser[userID]
	if u == nil {
		u = &userSession{
			container: m.newInstance(),
			userID:    userID,
			profile:   profile,
			id:        sessionID(),
			done:      make(chan struct{}),
		}
		m.sessionsByUser[userID] = u
		m.sessions.Add(1)
	}
	u.refs++
	m.mu.Unlock()

	// 加载 Profile 和启动容器可能很慢，不能阻塞其他用户。
	p, err := u.newPage(ctx)
	if err != nil {
		// 并发申请时启动只执行一次，但每个申请者都要归还自己的引用。
		m.release(u)
		slog.Warn("创建浏览器标签页失败", "err", err)
		return nil, errors.New("浏览器标签页创建失败，请稍后重试")
	}
	owner, cancel := context.WithCancel(context.Background())
	tab := &Tab{manager: m, page: p, preview: preview, owner: owner, cancel: cancel}
	go func() {
		select {
		case <-owner.Done():
		case <-m.stop:
			cancel()
			tab.Close()
		}
	}()
	return tab, nil
}

func (m *Manager) release(u *userSession) {
	m.mu.Lock()
	u.refs--
	if u.refs > 0 {
		m.mu.Unlock()
		return
	}
	// 先移出会话表，避免新标签页拿到正在销毁的容器。
	delete(m.sessionsByUser, u.userID)
	m.mu.Unlock()

	defer m.sessions.Done()
	close(u.done)
	if err := u.container.remove(); err != nil {
		slog.Warn("浏览器容器回收失败", "err", err)
	}
}

// Close 与 NewTab 共用一把锁，确保开始等待时不会再有新会话加入。
func (m *Manager) Close() {
	m.mu.Lock()
	select {
	case <-m.stop:
		m.mu.Unlock()
		return
	default:
		close(m.stop)
	}
	m.mu.Unlock()

	m.sessions.Wait()
}
