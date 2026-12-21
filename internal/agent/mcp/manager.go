package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"strings"
	"sync"
	"time"

	"gin-learn/internal/agent/tools"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/openai/openai-go/v3"
)

const (
	defaultCallTimeout   = 60 * time.Second
	defaultInitTimeout   = 15 * time.Second
	defaultRetryInterval = 30 * time.Second
)

// ServerConfig 描述单个远程 Streamable HTTP MCP 服务的接入配置。
type ServerConfig struct {
	Name    string
	Type    string
	URL     string
	Headers map[string]string
	Timeout time.Duration
	Enabled bool
}

type managedServer struct {
	cfg        ServerConfig
	httpClient *http.Client

	connMu      sync.Mutex // 串行化建连/重连，正常工具调用不持有此锁
	mu          sync.RWMutex
	session     *sdkmcp.ClientSession
	tools       []*sdkmcp.Tool
	lastAttempt time.Time
}

// Manager 基于官方 Go MCP SDK 统一管理多个远程 Streamable HTTP MCP 服务。
type Manager struct {
	servers       []*managedServer
	retryInterval time.Duration
}

// NewManager 按配置构建 MCP 管理器；配置非法或未启用的条目会跳过并记录告警，不阻断服务启动。
func NewManager(configs []ServerConfig, httpClient *http.Client) *Manager {
	m := &Manager{retryInterval: defaultRetryInterval}
	for _, cfg := range configs {
		if !cfg.Enabled {
			continue
		}
		cfg.Name = strings.TrimSpace(cfg.Name)
		cfg.URL = strings.TrimSpace(cfg.URL)
		if cfg.Name == "" || cfg.URL == "" {
			slog.Warn("MCP 服务配置缺少名称或 url，已跳过", "server", cfg.Name)
			continue
		}
		if cfg.Timeout <= 0 {
			cfg.Timeout = defaultCallTimeout
		}
		cfg.Headers = maps.Clone(cfg.Headers)

		m.servers = append(m.servers, &managedServer{
			cfg:        cfg,
			httpClient: clientWithHeaders(httpClient, cfg.Headers),
		})
	}
	return m
}

// Start 启动时并发连接所有已配置的 MCP 服务并拉取工具列表；单个服务失败仅记告警。
func (m *Manager) Start(ctx context.Context) {
	if m == nil || len(m.servers) == 0 {
		return
	}
	var wg sync.WaitGroup
	for _, srv := range m.servers {
		wg.Go(func() {
			if err := srv.connect(ctx); err != nil {
				slog.Warn("启动预热 MCP 服务失败，后续对话将自动重试", "server", srv.cfg.Name, "err", err)
				return
			}
			slog.Info("MCP 服务已连接", "server", srv.cfg.Name, "tools", len(srv.cachedTools()))
		})
	}
	wg.Wait()
}

// RegisterTools 把所有可用 MCP 服务的工具挂载到本轮对话的 tools.Registry 上。
// 工具名若与已有工具冲突，自动加 "<server>__" 前缀避免覆盖。
func (m *Manager) RegisterTools(ctx context.Context, reg *tools.Registry) {
	if m == nil || reg == nil || len(m.servers) == 0 {
		return
	}
	for _, srv := range m.servers {
		for _, tool := range m.toolsFor(ctx, srv) {
			name := tool.Name
			if name == "" {
				continue
			}
			if reg.Has(name) {
				prefixed := srv.cfg.Name + "__" + name
				if reg.Has(prefixed) {
					continue
				}
				slog.Warn("MCP 工具名与已有工具冲突，已自动添加服务前缀", "server", srv.cfg.Name, "tool", name, "registeredAs", prefixed)
				name = prefixed
			}

			remoteName := tool.Name
			schema, _ := tool.InputSchema.(map[string]any)
			reg.AddRaw(name, tool.Description, openai.FunctionParameters(schema), func(callCtx context.Context, args json.RawMessage) (string, error) {
				return srv.callTool(callCtx, remoteName, args)
			})
		}
	}
}

// Close 关闭所有已建立的 MCP 会话。
func (m *Manager) Close(_ context.Context) error {
	if m == nil || len(m.servers) == 0 {
		return nil
	}
	var errs []error
	for _, srv := range m.servers {
		if err := srv.closeSession(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (m *Manager) toolsFor(ctx context.Context, srv *managedServer) []*sdkmcp.Tool {
	srv.mu.RLock()
	hasSession := srv.session != nil
	list := srv.tools
	lastAttempt := srv.lastAttempt
	srv.mu.RUnlock()

	if hasSession {
		return list
	}
	if !lastAttempt.IsZero() && time.Since(lastAttempt) < m.retryInterval {
		return nil
	}
	if err := srv.connect(ctx); err != nil {
		slog.Warn("懒加载 MCP 工具列表失败", "server", srv.cfg.Name, "err", err)
		return nil
	}
	return srv.cachedTools()
}

func (s *managedServer) cachedTools() []*sdkmcp.Tool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.tools
}

func (s *managedServer) connect(ctx context.Context) error {
	s.connMu.Lock()
	defer s.connMu.Unlock()

	s.mu.Lock()
	s.lastAttempt = time.Now()
	old := s.session
	s.mu.Unlock()

	initCtx, cancel := withTimeout(ctx, defaultInitTimeout)
	defer cancel()

	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "gin-learn", Version: "0.1.0"}, nil)
	session, err := client.Connect(initCtx, &sdkmcp.StreamableClientTransport{
		Endpoint:             s.cfg.URL,
		HTTPClient:           s.httpClient,
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		return err
	}

	var list []*sdkmcp.Tool
	for tool, err := range session.Tools(initCtx, nil) {
		if err != nil {
			_ = session.Close()
			return err
		}
		list = append(list, tool)
	}

	s.mu.Lock()
	s.session = session
	s.tools = list
	s.mu.Unlock()

	if old != nil {
		_ = old.Close()
	}
	return nil
}

func (s *managedServer) callTool(ctx context.Context, toolName string, rawArgs json.RawMessage) (string, error) {
	args, err := parseArgs(rawArgs)
	if err != nil {
		return "", fmt.Errorf("工具 %s 参数 JSON 不合法: %w", toolName, err)
	}

	callCtx, cancel := withTimeout(ctx, s.cfg.Timeout)
	defer cancel()

	session := s.currentSession()
	if session == nil {
		if err := s.connect(callCtx); err != nil {
			return "", fmt.Errorf("连接 MCP(%s) 失败: %w", s.cfg.Name, err)
		}
		session = s.currentSession()
	}

	res, err := session.CallTool(callCtx, &sdkmcp.CallToolParams{Name: toolName, Arguments: args})
	if err != nil && callCtx.Err() == nil {
		// 会话可能因远端重启或超时失效，尝试重连一次
		if reconnErr := s.connect(callCtx); reconnErr == nil {
			res, err = s.currentSession().CallTool(callCtx, &sdkmcp.CallToolParams{Name: toolName, Arguments: args})
		}
	}
	if err != nil {
		return "", fmt.Errorf("调用 MCP 工具 %s 失败: %w", toolName, err)
	}

	text := formatResult(res)
	if res.IsError {
		if text == "" {
			text = "远端工具返回错误"
		}
		return "", errors.New(text)
	}
	return text, nil
}

func (s *managedServer) currentSession() *sdkmcp.ClientSession {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.session
}

func (s *managedServer) closeSession() error {
	s.mu.Lock()
	session := s.session
	s.session = nil
	s.mu.Unlock()
	if session == nil {
		return nil
	}
	return session.Close()
}

func parseArgs(raw json.RawMessage) (any, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return map[string]any{}, nil
	}
	var parsed any
	if err := json.Unmarshal(trimmed, &parsed); err != nil {
		return nil, err
	}
	if parsed == nil {
		return map[string]any{}, nil
	}
	return parsed, nil
}

func formatResult(res *sdkmcp.CallToolResult) string {
	var parts []string
	for _, c := range res.Content {
		switch v := c.(type) {
		case *sdkmcp.TextContent:
			if t := strings.TrimSpace(v.Text); t != "" {
				parts = append(parts, t)
			}
		case *sdkmcp.EmbeddedResource:
			if v.Resource != nil {
				if t := strings.TrimSpace(v.Resource.Text); t != "" {
					parts = append(parts, t)
				} else if v.Resource.URI != "" {
					parts = append(parts, fmt.Sprintf("[resource: %s]", v.Resource.URI))
				}
			}
		case *sdkmcp.ImageContent:
			parts = append(parts, fmt.Sprintf("[image: %s]", v.MIMEType))
		case *sdkmcp.AudioContent:
			parts = append(parts, fmt.Sprintf("[audio: %s]", v.MIMEType))
		default:
			if b, err := json.Marshal(c); err == nil {
				parts = append(parts, string(b))
			}
		}
	}
	if len(parts) == 0 && res.StructuredContent != nil {
		if b, err := json.Marshal(res.StructuredContent); err == nil {
			return string(b)
		}
	}
	return strings.Join(parts, "\n")
}

type headerTransport struct {
	base    http.RoundTripper
	headers map[string]string
}

func (t *headerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	for k, v := range t.headers {
		clone.Header.Set(k, v)
	}
	return t.base.RoundTrip(clone)
}

func clientWithHeaders(base *http.Client, headers map[string]string) *http.Client {
	if len(headers) == 0 {
		if base != nil {
			return base
		}
		return &http.Client{}
	}
	var copied http.Client
	if base != nil {
		copied = *base
	}
	rt := copied.Transport
	if rt == nil {
		rt = http.DefaultTransport
	}
	copied.Transport = &headerTransport{base: rt, headers: headers}
	return &copied
}

func withTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if d <= 0 {
		return ctx, func() {}
	}
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= d {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, d)
}
