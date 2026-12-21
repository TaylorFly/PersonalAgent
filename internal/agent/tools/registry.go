package tools

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/invopop/jsonschema"
	"github.com/openai/openai-go/v3"
)

type Tools = []openai.ChatCompletionToolUnionParam

// Registry 是"工具名 → 定义 + 执行函数"的一张表。
type Registry struct {
	defs []openai.ChatCompletionToolUnionParam
	fns  map[string]func(ctx context.Context, args json.RawMessage) (string, error)
}

func NewRegistry() *Registry {
	return &Registry{fns: map[string]func(context.Context, json.RawMessage) (string, error){}}
}

// Add 注册一个工具：
//
//   - 工具名、描述显式给
//
//   - 参数 schema 由 T 的 field tag 自动生成
//
//   - 参数反序列化也自动做，业务函数只拿强类型
//
//     tools := NewRegistry().Add("read_file", "读取文件", readFile)
func (r *Registry) Add[T any](name, desc string, fn func(ctx context.Context, in T) (string, error)) *Registry {
	r.defs = append(r.defs, openai.ChatCompletionFunctionTool(openai.FunctionDefinitionParam{
		Name:        name,
		Description: openai.String(desc),
		Parameters:  SchemaOf[T](),
	}))

	r.fns[name] = func(ctx context.Context, args json.RawMessage) (string, error) {
		var in T
		if len(args) > 0 {
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("%s 参数解析失败: %w", name, err)
			}
		}
		return fn(ctx, in)
	}
	return r
}

// AddRaw 注册一个运行时动态定义 schema 的工具（如 MCP 远端工具）。
// 参数直接以原始 JSON 传给 fn，schema 会补齐 OpenAI 所需的基础字段并清理 $schema。
func (r *Registry) AddRaw(name, desc string, params openai.FunctionParameters, fn func(ctx context.Context, args json.RawMessage) (string, error)) *Registry {
	if r.fns == nil {
		r.fns = map[string]func(ctx context.Context, args json.RawMessage) (string, error){}
	}
	r.defs = append(r.defs, openai.ChatCompletionFunctionTool(openai.FunctionDefinitionParam{
		Name:        name,
		Description: openai.String(desc),
		Parameters:  normalizeParameters(params),
	}))
	r.fns[name] = fn
	return r
}

// Has 判断指定工具名是否已注册，用于挂载外部工具时避免命名冲突。
func (r *Registry) Has(name string) bool {
	_, ok := r.fns[name]
	return ok
}

// ToolDefinitions 直接填到 ChatCompletionNewParams.Tools。
func (r *Registry) ToolDefinitions() []openai.ChatCompletionToolUnionParam { return r.defs }

// Run 按名字执行工具。错误会作为文本回给模型，所以这里的错误要写人话。
func (r *Registry) Run(ctx context.Context, name string, args json.RawMessage) (string, error) {
	fn, ok := r.fns[name]
	if !ok {
		return "", fmt.Errorf("未知工具 %q", name)
	}
	return fn(ctx, args)
}

func normalizeParameters(params openai.FunctionParameters) openai.FunctionParameters {
	normalized := make(map[string]any, len(params)+2)
	for k, v := range params {
		if k == "$schema" {
			continue
		}
		normalized[k] = v
	}
	if _, ok := normalized["type"]; !ok {
		normalized["type"] = "object"
	}
	if t, _ := normalized["type"].(string); t == "object" {
		if _, ok := normalized["properties"]; !ok {
			normalized["properties"] = map[string]any{}
		}
	}
	return openai.FunctionParameters(normalized)
}

// SchemaOf 从 struct 生成 JSON Schema（strict 模式需要的那份）。
func SchemaOf[T any]() openai.FunctionParameters {
	var zero T

	r := jsonschema.Reflector{
		DoNotReference:            true,  // 内联，不要 $ref
		AllowAdditionalProperties: false, // additionalProperties: false
	}
	b, err := json.Marshal(r.Reflect(&zero))
	if err != nil {
		panic("生成 schema 失败: " + err.Error())
	}

	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		panic("解析 schema 失败: " + err.Error())
	}
	delete(m, "$schema") // OpenAI 不认这个 key
	return openai.FunctionParameters(m)
}
