package tools

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/openai/openai-go/v3"
)

func TestRegistryAddRawNormalizesSchemaAndRuns(t *testing.T) {
	reg := NewRegistry()

	rawParams := openai.FunctionParameters{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"properties": map[string]any{
			"query": map[string]any{"type": "string"},
		},
		"required": []string{"query"},
	}

	var gotArgs string
	reg.AddRaw("tavily_search", "Search the web", rawParams, func(ctx context.Context, args json.RawMessage) (string, error) {
		gotArgs = string(args)
		return "ok", nil
	})

	if !reg.Has("tavily_search") {
		t.Fatal("Has should return true for registered tool")
	}
	if reg.Has("missing") {
		t.Fatal("Has should return false for unknown tool")
	}

	defs := reg.ToolDefinitions()
	if len(defs) != 1 || defs[0].OfFunction == nil {
		t.Fatalf("expected 1 function tool def, got %+v", defs)
	}
	params := defs[0].OfFunction.Function.Parameters
	if _, exists := params["$schema"]; exists {
		t.Fatal("$schema should be stripped from parameters")
	}
	if params["type"] != "object" {
		t.Fatalf("expected type=object, got %v", params["type"])
	}
	// 原入参不应被就地修改
	if _, exists := rawParams["$schema"]; !exists {
		t.Fatal("input map should not be mutated")
	}

	out, err := reg.Run(context.Background(), "tavily_search", json.RawMessage(`{"query":"golang"}`))
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if out != "ok" || gotArgs != `{"query":"golang"}` {
		t.Fatalf("unexpected result out=%q gotArgs=%q", out, gotArgs)
	}
}

func TestRegistryAddRawEmptySchema(t *testing.T) {
	reg := NewRegistry().AddRaw("ping", "Ping tool", nil, func(ctx context.Context, args json.RawMessage) (string, error) {
		return "pong", nil
	})

	params := reg.ToolDefinitions()[0].OfFunction.Function.Parameters
	if params["type"] != "object" {
		t.Fatalf("expected default type=object, got %v", params["type"])
	}
	if _, ok := params["properties"].(map[string]any); !ok {
		t.Fatalf("expected empty properties object, got %T", params["properties"])
	}
}
