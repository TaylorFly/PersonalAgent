package tools

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/invopop/jsonschema"
	"github.com/openai/openai-go/v3"
)

type Tools = []openai.ChatCompletionToolUnionParam

// Result 的图片只发给模型，避免把大段 Base64 写进事件和历史。
type Result struct {
	Text     string
	ImageURL string
}

// Registry 是"工具名 → 定义 + 执行函数"的一张表。
type Registry struct {
	defs []openai.ChatCompletionToolUnionParam
	fns  map[string]func(ctx context.Context, args json.RawMessage) (Result, error)
}

func NewRegistry() *Registry {
	return &Registry{fns: map[string]func(context.Context, json.RawMessage) (Result, error){}}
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
	return r.addResult(name, desc, func(ctx context.Context, in T) (Result, error) {
		text, err := fn(ctx, in)
		return Result{Text: text}, err
	})
}

func (r *Registry) addResult[T any](name, desc string, fn func(ctx context.Context, in T) (Result, error)) *Registry {
	r.defs = append(r.defs, openai.ChatCompletionFunctionTool(openai.FunctionDefinitionParam{
		Name:        name,
		Description: openai.String(desc),
		Parameters:  SchemaOf[T](),
	}))

	r.fns[name] = func(ctx context.Context, args json.RawMessage) (Result, error) {
		var in T
		if len(args) > 0 {
			if err := json.Unmarshal(args, &in); err != nil {
				return Result{}, fmt.Errorf("%s 参数解析失败: %w", name, err)
			}
		}
		return fn(ctx, in)
	}
	return r
}

// Has 判断指定工具名是否已注册。
func (r *Registry) Has(name string) bool {
	_, ok := r.fns[name]
	return ok
}

// ToolDefinitions 直接填到 ChatCompletionNewParams.Tools。
func (r *Registry) ToolDefinitions() []openai.ChatCompletionToolUnionParam { return r.defs }

// Run 按名字执行工具。错误会作为文本回给模型，所以这里的错误要写人话。
func (r *Registry) Run(ctx context.Context, name string, args json.RawMessage) (Result, error) {
	fn, ok := r.fns[name]
	if !ok {
		return Result{}, fmt.Errorf("未知工具 %q", name)
	}
	return fn(ctx, args)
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
