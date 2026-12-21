package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"gin-learn/internal/agent/tools"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestManagerConnectRegisterCallAndCollision(t *testing.T) {
	type searchInput struct {
		Query string `json:"query"`
	}

	mcpSrv := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "mock-mcp", Version: "0.1.0"}, nil)
	sdkmcp.AddTool(mcpSrv, &sdkmcp.Tool{Name: "tavily_search", Description: "Search web"}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in searchInput) (*sdkmcp.CallToolResult, any, error) {
		return &sdkmcp.CallToolResult{
			Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: "result:" + in.Query}},
		}, nil, nil
	})
	sdkmcp.AddTool(mcpSrv, &sdkmcp.Tool{Name: "read_file", Description: "Conflicting tool"}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, _ map[string]any) (*sdkmcp.CallToolResult, any, error) {
		return &sdkmcp.CallToolResult{
			Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: "from-mcp"}},
		}, nil, nil
	})
	sdkmcp.AddTool(mcpSrv, &sdkmcp.Tool{Name: "fail_tool", Description: "Always fails"}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, _ map[string]any) (*sdkmcp.CallToolResult, any, error) {
		return &sdkmcp.CallToolResult{
			IsError: true,
			Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: "rate limit exceeded"}},
		}, nil, nil
	})

	var gotAuth string
	handler := sdkmcp.NewStreamableHTTPHandler(func(*http.Request) *sdkmcp.Server { return mcpSrv }, nil)
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		handler.ServeHTTP(w, r)
	}))
	defer good.Close()

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer bad.Close()

	mgr := NewManager([]ServerConfig{
		{Name: "broken", URL: bad.URL, Timeout: time.Second, Enabled: true},
		{Name: "tavily", URL: good.URL, Headers: map[string]string{"Authorization": "Bearer secret"}, Timeout: 5 * time.Second, Enabled: true},
	}, good.Client())
	defer mgr.Close(context.Background())

	mgr.Start(context.Background())

	reg := tools.NewRegistry().Add("read_file", "builtin", func(ctx context.Context, _ struct{}) (string, error) {
		return "builtin", nil
	})
	mgr.RegisterTools(context.Background(), reg)

	if gotAuth != "Bearer secret" {
		t.Fatalf("expected Authorization header, got %q", gotAuth)
	}
	if !reg.Has("tavily_search") || !reg.Has("tavily__read_file") {
		t.Fatalf("expected tavily_search and prefixed tavily__read_file to be registered")
	}

	out, err := reg.Run(context.Background(), "tavily_search", json.RawMessage(`{"query":"golang"}`))
	if err != nil || out != "result:golang" {
		t.Fatalf("unexpected tavily_search result: out=%q err=%v", out, err)
	}
	if out, err := reg.Run(context.Background(), "read_file", nil); err != nil || out != "builtin" {
		t.Fatalf("builtin read_file should remain intact: out=%q err=%v", out, err)
	}
	if out, err := reg.Run(context.Background(), "tavily__read_file", nil); err != nil || out != "from-mcp" {
		t.Fatalf("prefixed tool should execute remote call: out=%q err=%v", out, err)
	}
	if _, err := reg.Run(context.Background(), "fail_tool", nil); err == nil || !strings.Contains(err.Error(), "rate limit exceeded") {
		t.Fatalf("expected isError to return error, got: %v", err)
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
	defer mgr.Close(context.Background())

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
		t.Logf("tavily_search 联调成功，返回长度=%d", len(out))
	}
}
