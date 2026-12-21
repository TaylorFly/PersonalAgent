package config

import (
	"testing"
	"time"
)

func TestLoadMCPConfigFromFlatEnvVars(t *testing.T) {
	cfg := loadMCPConfig([]string{
		"MCP_TAVILY_URL=https://tavily.ivanli.cc/mcp",
		"MCP_TAVILY_TOKEN=th-test-token",
		"MCP_TAVILY_TIMEOUT=90s",
		"MCP_CUSTOM_SEARCH_URL=https://search.example/mcp",
		"MCP_CUSTOM_SEARCH_TOKEN=Bearer already-prefixed",
		"MCP_EMPTY_URL=",
		"OTHER_VAR=ignored",
	})

	if len(cfg.Servers) != 2 {
		t.Fatalf("expected 2 servers, got %d: %+v", len(cfg.Servers), cfg.Servers)
	}

	// 按服务名排序，确保工具注册顺序稳定
	first := cfg.Servers[0]
	if first.Name != "custom-search" || first.URL != "https://search.example/mcp" || first.Headers["Authorization"] != "Bearer already-prefixed" || !first.Enabled {
		t.Fatalf("unexpected first server: %+v", first)
	}

	second := cfg.Servers[1]
	if second.Name != "tavily" || second.URL != "https://tavily.ivanli.cc/mcp" || second.Headers["Authorization"] != "Bearer th-test-token" || second.Timeout != 90*time.Second || !second.Enabled {
		t.Fatalf("unexpected second server: %+v", second)
	}
}
