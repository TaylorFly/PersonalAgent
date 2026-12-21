package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"gin-learn/internal/agent/tools"

	"github.com/openai/openai-go/v3"
)

const defaultRetryInterval = 30 * time.Second

type managedServer struct {
	client *Client

	mu          sync.RWMutex
	tools       []Tool
	loaded      bool
	lastAttempt time.Time
}

// Manager 统一管理多个远程 MCP Server 的生命周期、工具缓存与向 tools.Registry 的挂载。
type Manager struct {
	servers       []*managedServer
	retryInterval time.Duration
}

// NewManager 按配置构建 MCP 管理器；配置非法或未启用的条目会跳过并记录告警，不阻断服务启动。
func NewManager(configs []ServerConfig, httpClient *http.Client) *Manager {
	m := &Manager{
		retryInterval: defaultRetryInterval,
	}
	for _, cfg := range configs {
		if !cfg.Enabled {
			slog.Info("跳过已禁用的 MCP 服务", "server", cfg.Name)
			continue
		}
		client, err := NewClient(cfg, httpClient)
		if err != nil {
			slog.Warn("初始化 MCP 客户端配置失败，已跳过", "server", cfg.Name, "err", err)
			continue
		}
		m.servers = append(m.servers, &managedServer{client: client})
	}
	return m
}

// Start 启动时预热所有已配置的 MCP 服务并拉取工具列表。
// 单个服务暂时不可达时仅记告警，不返回致命错误，后续对话会按退避间隔懒重试。
func (m *Manager) Start(ctx context.Context) {
	if m == nil || len(m.servers) == 0 {
		return
	}
	var wg sync.WaitGroup
	for _, srv := range m.servers {
		wg.Go(func() {
			if err := m.refreshServer(ctx, srv); err != nil {
				slog.Warn("启动预热 MCP 服务失败，后续对话将自动重试", "server", srv.client.Name(), "err", err)
				return
			}
			srv.mu.RLock()
			count := len(srv.tools)
			srv.mu.RUnlock()
			slog.Info("MCP 服务已连接", "server", srv.client.Name(), "tools", count)
		})
	}
	wg.Wait()
}

// RegisterTools 把所有可用 MCP 服务的工具挂载到本轮对话的 tools.Registry 上。
// 如果某个工具名与已有内置工具冲突，自动加 "<server>__" 前缀避免覆盖。
func (m *Manager) RegisterTools(ctx context.Context, reg *tools.Registry) {
	if m == nil || reg == nil || len(m.servers) == 0 {
		return
	}
	for _, srv := range m.servers {
		list := m.getOrLazyLoadTools(ctx, srv)
		for _, tool := range list {
			name := tool.Name
			if name == "" {
				continue
			}
			if reg.Has(name) {
				prefixed := srv.client.Name() + "__" + name
				if reg.Has(prefixed) {
					slog.Warn("MCP 工具名冲突且前缀名仍冲突，已跳过", "server", srv.client.Name(), "tool", name)
					continue
				}
				slog.Warn("MCP 工具名与已有工具冲突，已自动添加服务前缀", "server", srv.client.Name(), "tool", name, "registeredAs", prefixed)
				name = prefixed
			}

			remoteName := tool.Name
			client := srv.client
			reg.AddRaw(name, tool.Description, openai.FunctionParameters(tool.InputSchema), func(callCtx context.Context, args json.RawMessage) (string, error) {
				return client.CallTool(callCtx, remoteName, args)
			})
		}
	}
}

// Close 优雅关闭所有 MCP 会话。
func (m *Manager) Close(ctx context.Context) error {
	if m == nil || len(m.servers) == 0 {
		return nil
	}
	var errs []error
	for _, srv := range m.servers {
		if err := srv.client.Close(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (m *Manager) getOrLazyLoadTools(ctx context.Context, srv *managedServer) []Tool {
	srv.mu.RLock()
	loaded := srv.loaded
	list := srv.tools
	lastAttempt := srv.lastAttempt
	srv.mu.RUnlock()

	if loaded {
		return list
	}
	if !lastAttempt.IsZero() && time.Since(lastAttempt) < m.retryInterval {
		return nil
	}
	if err := m.refreshServer(ctx, srv); err != nil {
		slog.Warn("懒加载 MCP 工具列表失败", "server", srv.client.Name(), "err", err)
		return nil
	}
	srv.mu.RLock()
	defer srv.mu.RUnlock()
	return srv.tools
}

func (m *Manager) refreshServer(ctx context.Context, srv *managedServer) error {
	srv.mu.Lock()
	srv.lastAttempt = time.Now()
	srv.mu.Unlock()

	list, err := srv.client.ListTools(ctx)
	if err != nil {
		return err
	}

	srv.mu.Lock()
	srv.tools = list
	srv.loaded = true
	srv.mu.Unlock()
	return nil
}
