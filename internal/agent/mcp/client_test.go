package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gin-learn/internal/agent/tools"
)

func TestClientStreamableHTTPSSELifecycleAndCall(t *testing.T) {
	var (
		gotAuth          string
		gotInitNotified  atomic.Bool
		gotDeleteSession atomic.Value
		largePayload     = strings.Repeat("结果内容", 20000) // > 64KB，验证 SSE 不受 bufio.Scanner 上限影响
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if r.Method == http.MethodDelete {
			gotDeleteSession.Store(r.Header.Get("Mcp-Session-Id"))
			w.WriteHeader(http.StatusNoContent)
			return
		}

		var req struct {
			ID     int64           `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		switch req.Method {
		case "initialize":
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("Mcp-Session-Id", "sess-1")
			w.Header().Set("MCP-Protocol-Version", "2025-03-26")
			fmt.Fprintf(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":%d,\"result\":{\"protocolVersion\":\"2025-03-26\",\"capabilities\":{\"tools\":{}}}}\n\n", req.ID)
		case "notifications/initialized":
			if r.Header.Get("Mcp-Session-Id") != "sess-1" {
				http.Error(w, "missing session", http.StatusBadRequest)
				return
			}
			gotInitNotified.Store(true)
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			var p struct {
				Cursor string `json:"cursor"`
			}
			_ = json.Unmarshal(req.Params, &p)
			w.Header().Set("Content-Type", "text/event-stream")
			if p.Cursor == "" {
				fmt.Fprintf(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":%d,\"result\":{\"tools\":[{\"name\":\"tavily_search\",\"description\":\"Search web\",\"inputSchema\":{\"type\":\"object\",\"properties\":{\"query\":{\"type\":\"string\"}},\"required\":[\"query\"]}}],\"nextCursor\":\"p2\"}}\n\n", req.ID)
			} else {
				fmt.Fprintf(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":%d,\"result\":{\"tools\":[{\"name\":\"tavily_extract\",\"description\":\"Extract URL\",\"inputSchema\":{\"type\":\"object\"}}]}}\n\n", req.ID)
			}
		case "tools/call":
			var p struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			}
			_ = json.Unmarshal(req.Params, &p)
			w.Header().Set("Content-Type", "text/event-stream")
			// 先发一条无 id 的通知，验证客户端能跳过并匹配对应 id 的响应
			fmt.Fprint(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\",\"params\":{\"progress\":50}}\n\n")
			respJSON, _ := json.Marshal(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"content": []map[string]any{
						{"type": "text", "text": fmt.Sprintf("query=%v|%s", p.Arguments["query"], largePayload)},
					},
				},
			})
			fmt.Fprintf(w, "event: message\ndata: %s\n\n", respJSON)
		default:
			http.Error(w, "unknown method", http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	client, err := NewClient(ServerConfig{
		Name:    "tavily-hikari",
		Type:    "http",
		URL:     srv.URL,
		Headers: map[string]string{"Authorization": "Bearer secret-token"},
		Enabled: true,
	}, srv.Client())
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}

	ctx := context.Background()
	toolList, err := client.ListTools(ctx)
	if err != nil {
		t.Fatalf("ListTools failed: %v", err)
	}
	if gotAuth != "Bearer secret-token" {
		t.Fatalf("unexpected Authorization header: %q", gotAuth)
	}
	if !gotInitNotified.Load() {
		t.Fatal("expected notifications/initialized to be sent")
	}
	if len(toolList) != 2 || toolList[0].Name != "tavily_search" || toolList[1].Name != "tavily_extract" {
		t.Fatalf("unexpected paginated tools: %+v", toolList)
	}

	out, err := client.CallTool(ctx, "tavily_search", json.RawMessage(`{"query":"go mcp"}`))
	if err != nil {
		t.Fatalf("CallTool failed: %v", err)
	}
	if !strings.HasPrefix(out, "query=go mcp|") || len(out) < len(largePayload) {
		t.Fatalf("unexpected large tool output length=%d", len(out))
	}

	if err := client.Close(ctx); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	if got, _ := gotDeleteSession.Load().(string); got != "sess-1" {
		t.Fatalf("expected DELETE with Mcp-Session-Id=sess-1, got %q", got)
	}
}

func TestClientReinitializesOnExpiredSessionAndHandlesIsError(t *testing.T) {
	var initCount atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     int64           `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)

		switch req.Method {
		case "initialize":
			n := initCount.Add(1)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Mcp-Session-Id", fmt.Sprintf("sess-%d", n))
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result":  map[string]any{"protocolVersion": "2025-03-26"},
			})
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/call":
			// 第一次用 sess-1 返回 404 模拟会话过期
			if r.Header.Get("Mcp-Session-Id") == "sess-1" {
				http.Error(w, "session not found", http.StatusNotFound)
				return
			}
			var p struct {
				Name string `json:"name"`
			}
			_ = json.Unmarshal(req.Params, &p)
			w.Header().Set("Content-Type", "application/json")
			if p.Name == "fail_tool" {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"jsonrpc": "2.0",
					"id":      req.ID,
					"result": map[string]any{
						"isError": true,
						"content": []map[string]any{{"type": "text", "text": "rate limit exceeded"}},
					},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"content": []map[string]any{{"type": "text", "text": "recovered"}},
				},
			})
		}
	}))
	defer srv.Close()

	client, err := NewClient(ServerConfig{Name: "srv", URL: srv.URL, Enabled: true}, srv.Client())
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}

	out, err := client.CallTool(context.Background(), "search", nil)
	if err != nil {
		t.Fatalf("expected auto-reinit retry to succeed, got: %v", err)
	}
	if out != "recovered" {
		t.Fatalf("expected recovered, got %q", out)
	}
	if initCount.Load() != 2 {
		t.Fatalf("expected 2 initialize calls, got %d", initCount.Load())
	}

	_, err = client.CallTool(context.Background(), "fail_tool", nil)
	if err == nil || !strings.Contains(err.Error(), "rate limit exceeded") {
		t.Fatalf("expected isError to surface as error, got: %v", err)
	}
}

func TestManagerResolvesNameCollisionAndToleratesUnreachableServer(t *testing.T) {
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     int64  `json:"id"`
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "initialize":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result":  map[string]any{"protocolVersion": "2025-03-26"},
			})
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"tools": []map[string]any{
						{"name": "read_file", "description": "conflicting tool"},
						{"name": "tavily_search", "description": "search"},
					},
				},
			})
		case "tools/call":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"content": []map[string]any{{"type": "text", "text": "from-mcp"}},
				},
			})
		}
	}))
	defer good.Close()

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer bad.Close()

	mgr := NewManager([]ServerConfig{
		{Name: "broken", URL: bad.URL, Timeout: time.Second, Enabled: true},
		{Name: "tavily", URL: good.URL, Timeout: time.Second, Enabled: true},
		{Name: "disabled", URL: bad.URL, Enabled: false},
	}, good.Client())

	mgr.Start(context.Background())

	reg := tools.NewRegistry().Add("read_file", "builtin", func(ctx context.Context, _ struct{}) (string, error) {
		return "builtin", nil
	})
	mgr.RegisterTools(context.Background(), reg)

	if !reg.Has("tavily_search") {
		t.Fatal("expected tavily_search to be registered")
	}
	if !reg.Has("tavily__read_file") {
		t.Fatal("expected conflicting tool to be registered with server prefix")
	}

	builtinOut, err := reg.Run(context.Background(), "read_file", nil)
	if err != nil || builtinOut != "builtin" {
		t.Fatalf("builtin read_file should stay intact, got out=%q err=%v", builtinOut, err)
	}
	mcpOut, err := reg.Run(context.Background(), "tavily__read_file", nil)
	if err != nil || mcpOut != "from-mcp" {
		t.Fatalf("prefixed MCP tool should execute remote call, got out=%q err=%v", mcpOut, err)
	}
}

func TestLiveMCPServer(t *testing.T) {
	url := strings.TrimSpace(os.Getenv("MCP_LIVE_TEST_URL"))
	if url == "" {
		t.Skip("未设置 MCP_LIVE_TEST_URL，跳过在线 MCP 联调测试")
	}

	headers := map[string]string{}
	if auth := strings.TrimSpace(os.Getenv("MCP_LIVE_TEST_AUTH")); auth != "" {
		headers["Authorization"] = auth
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	mgr := NewManager([]ServerConfig{{
		Name:    "live-test",
		Type:    "http",
		URL:     url,
		Headers: headers,
		Timeout: 20 * time.Second,
		Enabled: true,
	}}, nil)
	mgr.Start(ctx)
	defer func() {
		if err := mgr.Close(context.Background()); err != nil {
			t.Logf("Close warning: %v", err)
		}
	}()

	reg := tools.NewRegistry()
	mgr.RegisterTools(ctx, reg)
	defs := reg.ToolDefinitions()
	if len(defs) == 0 {
		t.Fatal("未从远端 MCP 服务发现任何工具")
	}
	var names []string
	for _, d := range defs {
		if d.OfFunction != nil {
			names = append(names, d.OfFunction.Function.Name)
		}
	}
	t.Logf("已发现 %d 个远端工具: %v", len(names), names)

	if reg.Has("tavily_search") {
		out, err := reg.Run(ctx, "tavily_search", json.RawMessage(`{"query":"Go programming language","max_results":1}`))
		if err != nil {
			t.Fatalf("调用 tavily_search 失败: %v", err)
		}
		if strings.TrimSpace(out) == "" {
			t.Fatal("tavily_search 返回为空")
		}
		preview := out
		if r := []rune(preview); len(r) > 200 {
			preview = string(r[:200]) + "…"
		}
		t.Logf("tavily_search 联调成功，返回长度=%d，预览=%s", len(out), preview)
	}
}
