package tools

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRegisterTavily(t *testing.T) {
	reg := NewRegistry()
	RegisterTavily(reg, "")
	if reg.Has("tavily_search") {
		t.Fatal("registered search without a key")
	}
	RegisterTavily(reg, "test-key")
	props := reg.ToolDefinitions()[0].OfFunction.Function.Parameters["properties"].(map[string]any)
	if len(props) != 1 || props["query"] == nil {
		t.Fatalf("unexpected search parameters: %v", props)
	}
	if _, err := reg.Run(t.Context(), "tavily_search", json.RawMessage(`{"query":" "}`)); err == nil {
		t.Fatal("accepted blank query")
	}
}

func TestTavilySearch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer test-key" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("unexpected search request")
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body) != 3 || body["query"] != "测试" || body["search_depth"] != "basic" || body["max_results"] != float64(5) {
			t.Errorf("unexpected body: %v", body)
		}
		w.Write([]byte(`{"results":[{"title":"标题","url":"https://example.org","content":"摘要"},{"title":"第二条"}]}`))
	}))
	defer server.Close()
	got, err := tavilySearch(t.Context(), server.URL, "test-key", " 测试 ")
	if err != nil || !strings.Contains(got, "1. 标题\nhttps://example.org\n摘要\n\n2. 第二条") {
		t.Fatalf("unexpected results: %q, %v", got, err)
	}
}

func TestTavilySearchError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "invalid test-key", http.StatusUnauthorized)
	}))
	defer server.Close()
	_, err := tavilySearch(t.Context(), server.URL, "test-key", "test")
	if err == nil || !strings.Contains(err.Error(), "401") || strings.Contains(err.Error(), "test-key") {
		t.Fatalf("unexpected error: %v", err)
	}
}
