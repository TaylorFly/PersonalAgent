package sandbox

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"sync"
)

// WorkspaceStore 定义远端工作区持久化接口（由 OSS/MinIO 实现）。
type WorkspaceStore interface {
	DownloadDir(ctx context.Context, sessionID, dstDir string) (found bool, err error)
	UploadDir(ctx context.Context, sessionID, srcDir string) error
}

// Manager 维护本机热容器池，并在冷启动恢复与空闲休眠时同步远端存储。
type Manager struct {
	store WorkspaceStore
	seed  map[string]string
	opts  Options

	mu sync.Mutex
	m  map[string]*Docker
}

func NewManager(store WorkspaceStore, seed map[string]string, opts Options) *Manager {
	return &Manager{
		store: store,
		seed:  seed,
		opts:  opts,
		m:     make(map[string]*Docker),
	}
}

// Acquire 获取或启动 sessionID 对应的容器：
//   - 若本机容器池命中且仍在运行，直接复用（高频多轮对话热路径）；
//   - 若未命中，则尝试从远端存储恢复目录后再启动容器（冷启动恢复）。
func (m *Manager) Acquire(ctx context.Context, sessionID string) (*Docker, error) {
	m.mu.Lock()
	d, ok := m.m[sessionID]
	m.mu.Unlock()

	if ok {
		if d.IsRunning(ctx) {
			return d, nil
		}
		m.mu.Lock()
		if m.m[sessionID] == d {
			delete(m.m, sessionID)
		}
		m.mu.Unlock()
	}

	hostWS, err := workspacePath(m.opts.baseDir(), sessionID)
	if err != nil {
		return nil, err
	}
	if err := m.restoreWorkspace(ctx, sessionID, hostWS); err != nil {
		return nil, err
	}

	d, err = Start(ctx, sessionID, m.seed, m.opts)
	if err != nil {
		return nil, err
	}

	m.mu.Lock()
	m.m[sessionID] = d
	m.mu.Unlock()
	return d, nil
}

func (m *Manager) restoreWorkspace(ctx context.Context, sessionID, hostWS string) error {
	if m.store == nil {
		return nil
	}
	if _, err := os.Stat(hostWS); !os.IsNotExist(err) {
		return nil
	}

	found, err := m.store.DownloadDir(ctx, sessionID, hostWS)
	if err != nil {
		return fmt.Errorf("恢复工作区失败: %w", err)
	}
	if found {
		slog.Info("冷启动已恢复远端工作区", "sessionID", sessionID)
	} else {
		slog.Info("新会话初始化空白工作区", "sessionID", sessionID)
	}
	return nil
}

// Hibernate 休眠指定会话：先销毁容器确保无进程写入，再上传 OSS 并清理本地目录。
// 上传失败时保留本地目录，防止数据丢失。
func (m *Manager) Hibernate(ctx context.Context, sessionID string) error {
	m.mu.Lock()
	d := m.m[sessionID]
	delete(m.m, sessionID)
	m.mu.Unlock()

	if d == nil {
		return nil
	}

	if err := d.Close(); err != nil {
		return fmt.Errorf("休眠销毁容器失败: %w", err)
	}
	if m.store != nil {
		if err := m.store.UploadDir(ctx, sessionID, d.Workspace()); err != nil {
			return fmt.Errorf("休眠上传工作区失败: %w", err)
		}
	}
	if err := os.RemoveAll(d.Workspace()); err != nil {
		return fmt.Errorf("清理本地工作区失败: %w", err)
	}
	slog.Info("沙箱已休眠并归档", "sessionID", sessionID)
	return nil
}

func (m *Manager) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, d := range m.m {
		_ = d.Close()
		delete(m.m, k)
	}
	return nil
}
