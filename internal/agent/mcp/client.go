package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultProtocolVersion = "2025-03-26"
	defaultCallTimeout     = 60 * time.Second
	defaultInitTimeout     = 15 * time.Second
	maxErrorBodyBytes      = 1024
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

// Tool 是远端 MCP Server 通过 tools/list 暴露的工具定义。
type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

// Client 实现 MCP Streamable HTTP（2025-03-26）客户端，支持并发调用与会话失效自动重连。
type Client struct {
	cfg        ServerConfig
	httpClient *http.Client
	nextID     atomic.Int64

	initMu          sync.Mutex // 串行化初始化/重连，正常工具调用不持有此锁
	stateMu         sync.RWMutex
	initialized     bool
	sessionID       string
	protocolVersion string
}

// NewClient 创建一个 Streamable HTTP MCP 客户端。
func NewClient(cfg ServerConfig, httpClient *http.Client) (*Client, error) {
	cfg.Name = strings.TrimSpace(cfg.Name)
	cfg.URL = strings.TrimSpace(cfg.URL)
	if cfg.Name == "" {
		return nil, errors.New("MCP 服务名称不能为空")
	}
	if cfg.URL == "" {
		return nil, fmt.Errorf("MCP 服务 %q 缺少 url", cfg.Name)
	}
	t := strings.ToLower(strings.TrimSpace(cfg.Type))
	if t != "" && t != "http" && t != "streamable-http" && t != "streamable_http" {
		return nil, fmt.Errorf("MCP 服务 %q 暂不支持传输类型 %q（当前支持 http / streamable-http）", cfg.Name, cfg.Type)
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultCallTimeout
	}
	if len(cfg.Headers) > 0 {
		cfg.Headers = maps.Clone(cfg.Headers)
	}
	if httpClient == nil {
		httpClient = &http.Client{}
	}
	return &Client{
		cfg:        cfg,
		httpClient: httpClient,
	}, nil
}

// Name 返回 MCP 服务名称。
func (c *Client) Name() string { return c.cfg.Name }

// Initialize 与远端 MCP 服务完成 initialize 握手并发送 notifications/initialized。
func (c *Client) Initialize(ctx context.Context) error {
	c.initMu.Lock()
	defer c.initMu.Unlock()

	if c.isInitialized() {
		return nil
	}
	return c.initializeLocked(ctx)
}

func (c *Client) initializeLocked(ctx context.Context) error {
	initCtx, cancel := withDefaultTimeout(ctx, defaultInitTimeout)
	defer cancel()

	params := map[string]any{
		"protocolVersion": defaultProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo": map[string]string{
			"name":    "gin-learn",
			"version": "0.1.0",
		},
	}

	rawResult, sessionID, respProto, err := c.doJSONRPC(initCtx, "initialize", params, "", "")
	if err != nil {
		return fmt.Errorf("MCP(%s) initialize 失败: %w", c.cfg.Name, err)
	}

	var initRes struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if len(rawResult) > 0 {
		_ = json.Unmarshal(rawResult, &initRes)
	}

	proto := strings.TrimSpace(initRes.ProtocolVersion)
	if proto == "" {
		proto = strings.TrimSpace(respProto)
	}
	if proto == "" {
		proto = defaultProtocolVersion
	}

	// 发送 notifications/initialized；按规范允许返回 202/200/204 空响应。
	if err := c.doNotification(initCtx, "notifications/initialized", sessionID, proto); err != nil {
		return fmt.Errorf("MCP(%s) notifications/initialized 失败: %w", c.cfg.Name, err)
	}

	c.stateMu.Lock()
	c.sessionID = sessionID
	c.protocolVersion = proto
	c.initialized = true
	c.stateMu.Unlock()
	return nil
}

// ListTools 拉取远端 MCP 服务暴露的全部工具（自动处理 nextCursor 分页）。
func (c *Client) ListTools(ctx context.Context) ([]Tool, error) {
	if err := c.Initialize(ctx); err != nil {
		return nil, err
	}

	var all []Tool
	cursor := ""
	for page := 0; page < 50; page++ {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}

		raw, err := c.callWithSessionRetry(ctx, "tools/list", params)
		if err != nil {
			return nil, fmt.Errorf("MCP(%s) tools/list 失败: %w", c.cfg.Name, err)
		}

		var res struct {
			Tools      []Tool `json:"tools"`
			NextCursor string `json:"nextCursor"`
		}
		if err := json.Unmarshal(raw, &res); err != nil {
			return nil, fmt.Errorf("MCP(%s) 解析 tools/list 响应失败: %w", c.cfg.Name, err)
		}
		all = append(all, res.Tools...)
		if res.NextCursor == "" {
			break
		}
		cursor = res.NextCursor
	}
	return all, nil
}

// CallTool 调用远端 MCP 工具，并将返回内容整理成适合回填给 LLM 的纯文本。
func (c *Client) CallTool(ctx context.Context, toolName string, rawArgs json.RawMessage) (string, error) {
	if err := c.Initialize(ctx); err != nil {
		return "", err
	}

	callCtx, cancel := withDefaultTimeout(ctx, c.cfg.Timeout)
	defer cancel()

	args := any(map[string]any{})
	trimmed := bytes.TrimSpace(rawArgs)
	if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
		var parsed any
		if err := json.Unmarshal(trimmed, &parsed); err != nil {
			return "", fmt.Errorf("工具 %s 参数 JSON 不合法: %w", toolName, err)
		}
		if parsed != nil {
			args = parsed
		}
	}

	raw, err := c.callWithSessionRetry(callCtx, "tools/call", map[string]any{
		"name":      toolName,
		"arguments": args,
	})
	if err != nil {
		return "", fmt.Errorf("调用 MCP 工具 %s 失败: %w", toolName, err)
	}

	var res callToolResult
	if err := json.Unmarshal(raw, &res); err != nil {
		return "", fmt.Errorf("解析 MCP 工具 %s 返回结果失败: %w", toolName, err)
	}

	text := formatCallToolResult(res)
	if res.IsError {
		if text == "" {
			text = "远端工具返回错误（无详细说明）"
		}
		return "", errors.New(text)
	}
	return text, nil
}

// Close 尝试通知远端关闭 MCP 会话（HTTP DELETE）并清理本地会话状态。
func (c *Client) Close(ctx context.Context) error {
	c.stateMu.Lock()
	sessionID := c.sessionID
	proto := c.protocolVersion
	c.sessionID = ""
	c.protocolVersion = ""
	c.initialized = false
	c.stateMu.Unlock()

	if sessionID == "" {
		return nil
	}

	closeCtx, cancel := withDefaultTimeout(ctx, 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(closeCtx, http.MethodDelete, c.cfg.URL, nil)
	if err != nil {
		return err
	}
	c.applyHeaders(req, sessionID, proto)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()
	// 部分服务端不支持 DELETE（400/405）或会话已过期（404），均视为已关闭。
	if resp.StatusCode >= 200 && resp.StatusCode < 300 ||
		resp.StatusCode == http.StatusBadRequest ||
		resp.StatusCode == http.StatusNotFound ||
		resp.StatusCode == http.StatusMethodNotAllowed {
		return nil
	}
	return fmt.Errorf("MCP(%s) 关闭会话失败: HTTP %d", c.cfg.Name, resp.StatusCode)
}

func (c *Client) isInitialized() bool {
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()
	return c.initialized
}

func (c *Client) snapshotSession() (sessionID, proto string) {
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()
	return c.sessionID, c.protocolVersion
}

func (c *Client) resetSessionIfMatch(staleSessionID string) {
	c.stateMu.Lock()
	if c.sessionID == staleSessionID {
		c.sessionID = ""
		c.protocolVersion = ""
		c.initialized = false
	}
	c.stateMu.Unlock()
}

func (c *Client) callWithSessionRetry(ctx context.Context, method string, params any) (json.RawMessage, error) {
	sessionID, proto := c.snapshotSession()
	raw, newSessionID, newProto, err := c.doJSONRPC(ctx, method, params, sessionID, proto)
	if err == nil {
		c.updateSessionIfChanged(newSessionID, newProto)
		return raw, nil
	}

	// 按 Streamable HTTP 规范，会话过期时服务端返回 404；重建一次会话并重试。
	if !isSessionExpiredErr(err, sessionID) || ctx.Err() != nil {
		return nil, err
	}

	c.initMu.Lock()
	c.resetSessionIfMatch(sessionID)
	reinitErr := c.initializeLocked(ctx)
	c.initMu.Unlock()
	if reinitErr != nil {
		return nil, reinitErr
	}

	sessionID, proto = c.snapshotSession()
	raw, newSessionID, newProto, err = c.doJSONRPC(ctx, method, params, sessionID, proto)
	if err == nil {
		c.updateSessionIfChanged(newSessionID, newProto)
	}
	return raw, err
}

func (c *Client) updateSessionIfChanged(sessionID, proto string) {
	if sessionID == "" && proto == "" {
		return
	}
	c.stateMu.Lock()
	if sessionID != "" {
		c.sessionID = sessionID
	}
	if proto != "" {
		c.protocolVersion = proto
	}
	c.stateMu.Unlock()
}

type httpStatusError struct {
	StatusCode int
	Body       string
}

func (e *httpStatusError) Error() string {
	if e.Body == "" {
		return fmt.Sprintf("HTTP %d", e.StatusCode)
	}
	return fmt.Sprintf("HTTP %d: %s", e.StatusCode, e.Body)
}

func isSessionExpiredErr(err error, sentSessionID string) bool {
	if sentSessionID == "" {
		return false
	}
	var statusErr *httpStatusError
	if errors.As(err, &statusErr) {
		if statusErr.StatusCode == http.StatusNotFound {
			return true
		}
		if statusErr.StatusCode == http.StatusBadRequest && strings.Contains(strings.ToLower(statusErr.Body), "session") {
			return true
		}
	}
	return false
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
}

func (c *Client) doNotification(ctx context.Context, method, sessionID, proto string) error {
	body, err := json.Marshal(rpcRequest{
		JSONRPC: "2.0",
		Method:  method,
	})
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	c.applyHeaders(req, sessionID, proto)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return readStatusError(resp)
	}
	return nil
}

func (c *Client) doJSONRPC(ctx context.Context, method string, params any, sessionID, proto string) (json.RawMessage, string, string, error) {
	id := c.nextID.Add(1)
	body, err := json.Marshal(rpcRequest{
		JSONRPC: "2.0",
		ID:      id,
		Method:  method,
		Params:  params,
	})
	if err != nil {
		return nil, "", "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.URL, bytes.NewReader(body))
	if err != nil {
		return nil, "", "", err
	}
	c.applyHeaders(req, sessionID, proto)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, "", "", err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", "", readStatusError(resp)
	}

	respSession := strings.TrimSpace(resp.Header.Get("Mcp-Session-Id"))
	respProto := strings.TrimSpace(resp.Header.Get("MCP-Protocol-Version"))
	contentType := strings.ToLower(resp.Header.Get("Content-Type"))

	var rpcResp *rpcResponse
	switch {
	case strings.Contains(contentType, "text/event-stream"):
		rpcResp, err = readSSEResponse(resp.Body, id)
	default:
		rpcResp, err = readJSONResponse(resp.Body, id)
	}
	if err != nil {
		return nil, respSession, respProto, err
	}
	if rpcResp.Error != nil {
		return nil, respSession, respProto, fmt.Errorf("JSON-RPC 错误 %d: %s", rpcResp.Error.Code, rpcResp.Error.Message)
	}
	return rpcResp.Result, respSession, respProto, nil
}

func (c *Client) applyHeaders(req *http.Request, sessionID, proto string) {
	for k, v := range c.cfg.Headers {
		req.Header.Set(k, v)
	}
	if sessionID != "" {
		req.Header.Set("Mcp-Session-Id", sessionID)
	}
	if proto != "" {
		req.Header.Set("MCP-Protocol-Version", proto)
	}
}

func readStatusError(resp *http.Response) error {
	snippet, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyBytes))
	return &httpStatusError{
		StatusCode: resp.StatusCode,
		Body:       strings.TrimSpace(string(snippet)),
	}
}

func readJSONResponse(r io.Reader, wantID int64) (*rpcResponse, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, errors.New("空响应")
	}

	// 支持单条对象或批量数组响应
	if trimmed[0] == '[' {
		var batch []rpcResponse
		if err := json.Unmarshal(trimmed, &batch); err != nil {
			return nil, fmt.Errorf("解析批量 JSON-RPC 响应失败: %w", err)
		}
		for i := range batch {
			if matchRPCID(batch[i].ID, wantID) {
				return &batch[i], nil
			}
		}
		return nil, fmt.Errorf("批量响应中未找到 id=%d", wantID)
	}

	var single rpcResponse
	if err := json.Unmarshal(trimmed, &single); err != nil {
		return nil, fmt.Errorf("解析 JSON-RPC 响应失败: %w", err)
	}
	return &single, nil
}

// readSSEResponse 从 text/event-stream 中提取对应 id 的 JSON-RPC 响应。
// 使用 bufio.Reader 而非 bufio.Scanner，避免单行搜索结果超过 64KB 时截断失败。
func readSSEResponse(r io.Reader, wantID int64) (*rpcResponse, error) {
	br := bufio.NewReader(r)
	var dataLines []string

	flush := func() (*rpcResponse, error) {
		if len(dataLines) == 0 {
			return nil, nil
		}
		payload := strings.TrimSpace(strings.Join(dataLines, "\n"))
		dataLines = dataLines[:0]
		if payload == "" {
			return nil, nil
		}

		var msg rpcResponse
		if err := json.Unmarshal([]byte(payload), &msg); err != nil {
			return nil, fmt.Errorf("解析 SSE JSON-RPC 消息失败: %w", err)
		}
		// 跳过服务端推送的通知或其它无关消息
		if len(msg.ID) == 0 || bytes.Equal(bytes.TrimSpace(msg.ID), []byte("null")) {
			return nil, nil
		}
		if matchRPCID(msg.ID, wantID) {
			return &msg, nil
		}
		return nil, nil
	}

	for {
		line, err := br.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")

		if line == "" {
			if msg, ferr := flush(); ferr != nil {
				return nil, ferr
			} else if msg != nil {
				return msg, nil
			}
		} else if strings.HasPrefix(line, "data:") {
			value := strings.TrimPrefix(line, "data:")
			value = strings.TrimPrefix(value, " ")
			dataLines = append(dataLines, value)
		}

		if errors.Is(err, io.EOF) {
			if msg, ferr := flush(); ferr != nil {
				return nil, ferr
			} else if msg != nil {
				return msg, nil
			}
			return nil, fmt.Errorf("SSE 流结束前未收到 id=%d 的响应", wantID)
		}
	}
}

func matchRPCID(raw json.RawMessage, wantID int64) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return false
	}
	var num int64
	if err := json.Unmarshal(trimmed, &num); err == nil {
		return num == wantID
	}
	var str string
	if err := json.Unmarshal(trimmed, &str); err == nil {
		return str == fmt.Sprintf("%d", wantID)
	}
	return false
}

type callToolResult struct {
	Content           []contentBlock  `json:"content"`
	StructuredContent json.RawMessage `json:"structuredContent,omitempty"`
	IsError           bool            `json:"isError,omitempty"`
}

type contentBlock struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	MIMEType string `json:"mimeType,omitempty"`
	Resource *struct {
		URI      string `json:"uri,omitempty"`
		Text     string `json:"text,omitempty"`
		MIMEType string `json:"mimeType,omitempty"`
	} `json:"resource,omitempty"`
}

func formatCallToolResult(res callToolResult) string {
	var parts []string
	for _, b := range res.Content {
		switch b.Type {
		case "text":
			if s := strings.TrimSpace(b.Text); s != "" {
				parts = append(parts, s)
			}
		case "resource":
			if b.Resource != nil {
				if s := strings.TrimSpace(b.Resource.Text); s != "" {
					parts = append(parts, s)
				} else if b.Resource.URI != "" {
					parts = append(parts, fmt.Sprintf("[resource: %s]", b.Resource.URI))
				}
			}
		case "image", "audio":
			if b.MIMEType != "" {
				parts = append(parts, fmt.Sprintf("[%s: %s]", b.Type, b.MIMEType))
			} else {
				parts = append(parts, fmt.Sprintf("[%s]", b.Type))
			}
		default:
			if raw, err := json.Marshal(b); err == nil {
				parts = append(parts, string(raw))
			}
		}
	}
	if len(parts) == 0 {
		structured := strings.TrimSpace(string(res.StructuredContent))
		if structured != "" && structured != "null" {
			return structured
		}
	}
	return strings.Join(parts, "\n")
}

func withDefaultTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if d <= 0 {
		return ctx, func() {}
	}
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= d {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, d)
}
