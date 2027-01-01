package browser

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
)

type instance interface {
	start(context.Context) error
	call(context.Context, command) (response, error)
	remove() error
}

// ProfileStore 负责按用户读写浏览器网站状态（Cookie 与站点存储）。实现应无状态且并发安全。
type ProfileStore interface {
	Load(ctx context.Context, userID int64) (json.RawMessage, error)
	Save(ctx context.Context, userID int64, state json.RawMessage) error
}

// Manager 让同一用户的标签页共享一个浏览器容器。最后一个标签页释放后立即销毁容器。
type Manager struct {
	newInstance func() instance
	profiles    ProfileStore

	ctx    context.Context
	cancel context.CancelFunc

	mu       sync.Mutex // 只保护会话表、引用计数与关闭标记，不跨容器启停持有
	closed   bool
	sessions map[int64]*userSession
	wg       sync.WaitGroup // 停机时等待全部容器回收完成
}

func newManager(profiles ProfileStore) *Manager {
	ctx, cancel := context.WithCancel(context.Background())
	return &Manager{
		profiles: profiles,
		ctx:      ctx,
		cancel:   cancel,
		sessions: make(map[int64]*userSession),
	}
}

// OpenTab 为 userID 创建独立标签页。同一用户复用同一个容器与网站状态，调用方负责 Close。
func (m *Manager) OpenTab(ctx context.Context, userID int64) (*Tab, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil, ErrBusy
	}
	u := m.sessions[userID]
	if u == nil {
		u = newUserSession(m.ctx, m.newInstance(), userID, m.profiles, m.wg.Done)
		m.sessions[userID] = u
		m.wg.Add(1)
		go u.start()
	}
	u.refs++
	m.mu.Unlock()

	tabID, err := u.createPage(ctx)
	if err != nil {
		m.release(u)
		slog.Warn("创建浏览器标签页失败", "userID", userID, "err", err)
		return nil, errors.New("浏览器标签页创建失败，请稍后重试")
	}
	return &Tab{manager: m, session: u, id: tabID}, nil
}

func (m *Manager) release(u *userSession) {
	m.mu.Lock()
	u.refs--
	if u.refs > 0 {
		m.mu.Unlock()
		return
	}
	// 先移出会话表，避免新标签页拿到正在销毁的容器。
	if m.sessions[u.userID] == u {
		delete(m.sessions, u.userID)
	}
	m.mu.Unlock()

	u.destroy()
}

// Close 拒绝新申请，取消所有活跃会话并等待全部容器销毁完成。
func (m *Manager) Close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	active := make([]*userSession, 0, len(m.sessions))
	for _, u := range m.sessions {
		active = append(active, u)
	}
	clear(m.sessions)
	m.mu.Unlock()

	m.cancel()
	for _, u := range active {
		u.destroy()
	}
	m.wg.Wait()
}
