package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"runtime"
	"strings"

	"github.com/invopop/jsonschema"
	"github.com/openai/openai-go/v3"
)

// Handler 是注册后统一的可调用形态：入参永远是 JSON 字节。
type Handler func(ctx context.Context, args json.RawMessage) (string, error)

// Entry 是注册表里的一条记录：给模型的定义 + 本地执行闭包。
type Entry struct {
	Name        string
	Description string
	// ArgType 是工具函数的入参类型（必须是具体类型）。
	ArgType reflect.Type
	// Def 可以直接塞进 ChatCompletionNewParams.Tools。
	Def openai.ChatCompletionToolUnionParam

	fn  reflect.Value
	run Handler
}

type Registry struct {
	order []string // 保持注册顺序，Tools 数组顺序稳定（对 prompt 缓存友好）
	m     map[string]*Entry
}

func NewRegistry() *Registry {
	return &Registry{
		order: make([]string, 0, 8),
		m:     make(map[string]*Entry, 8),
	}
}

var (
	contextType = reflect.TypeFor[context.Context]()
	errorType   = reflect.TypeFor[error]()
)

// AddTool 用函数名当工具名。
// fn 必须形如：func(ctx context.Context, in T) (string, error)
//
//	tools.NewRegistry().AddTool("读取文件内容", ReadFile)
func (r *Registry) AddTool(desc string, fn any) *Registry {
	return r.AddToolAs(funcName(fn), desc, fn)
}

// AddToolAs 显式指定工具名（更推荐：工具名是暴露给模型看的 API 名，
// 建议用 snake_case，别让它跟着 Go 函数名一起重命名）。
//
//	tools.NewRegistry().AddToolAs("read_file", "读取文件内容", ReadFile)
func (r *Registry) AddToolAs(name, desc string, fn any) *Registry {
	name = strings.TrimSpace(name)
	if name == "" {
		panic("tools: 工具名不能为空")
	}
	if _, dup := r.m[name]; dup {
		panic("tools: 工具名重复: " + name)
	}

	fv := reflect.ValueOf(fn)
	if !fv.IsValid() || fv.Kind() != reflect.Func {
		panic("tools: " + name + " 不是函数")
	}
	ft := fv.Type()
	if ft.NumIn() != 2 || ft.NumOut() != 2 {
		panic("tools: " + name + " 签名必须是 func(ctx context.Context, in T) (string, error)")
	}
	if !ft.In(0).Implements(contextType) {
		panic("tools: " + name + " 第一个参数必须是 context.Context")
	}
	if ft.Out(0).Kind() != reflect.String || !ft.Out(1).Implements(errorType) {
		panic("tools: " + name + " 返回值必须是 (string, error)")
	}

	argType := ft.In(1)
	switch argType.Kind() {
	case reflect.Interface, reflect.Pointer, reflect.Map, reflect.Slice:
		// []byte / json.RawMessage / any 都无法生成有意义的 schema
		panic("tools: " + name + " 的入参必须是具体 struct，不能是 " + argType.String())
	}

	e := &Entry{
		Name:        name,
		Description: desc,
		ArgType:     argType,
		Def: openai.ChatCompletionFunctionTool(openai.FunctionDefinitionParam{
			Name:        name,
			Description: openai.String(desc),
			Parameters:  SchemaOfType(argType),
		}),
		fn: fv,
	}

	// 闭包：JSON → struct → 调用原函数。这段由注册时生成一次，业务代码不用写。
	e.run = func(ctx context.Context, raw json.RawMessage) (string, error) {
		argPtr := reflect.New(argType) // *T
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, argPtr.Interface()); err != nil {
				return "", fmt.Errorf("%s 参数解析失败: %w", name, err)
			}
		}
		out := fv.Call([]reflect.Value{reflect.ValueOf(ctx), argPtr.Elem()})
		if errVal := out[1]; !errVal.IsNil() {
			return out[0].String(), errVal.Interface().(error)
		}
		return out[0].String(), nil
	}

	r.order = append(r.order, name)
	r.m[name] = e
	return r
}

// ToolDefinitions 返回可以直接填进 ChatCompletionNewParams.Tools 的数组。
//
//	resp, err := client.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
//	    Model:    model,
//	    Messages: msgs,
//	    Tools:    reg.ToolDefinitions(),
//	})
func (r *Registry) ToolDefinitions() []openai.ChatCompletionToolUnionParam {
	out := make([]openai.ChatCompletionToolUnionParam, 0, len(r.order))
	for _, n := range r.order {
		out = append(out, r.m[n].Def)
	}
	return out
}

// Names 返回注册的工具名，调试用。
func (r *Registry) Names() []string { return append([]string(nil), r.order...) }

// Run 按工具名执行。unknown 工具返回错误而不是 panic，
// 这样可以把错误文本回给模型让它自己纠正。
func (r *Registry) Run(ctx context.Context, toolName string, args json.RawMessage) (string, error) {
	e, ok := r.m[toolName]
	if !ok {
		return "", fmt.Errorf("未知工具 %q", toolName)
	}
	return e.run(ctx, args)
}

// ---- schema 生成 ----

// SchemaOf 从类型参数生成 JSON Schema。
func SchemaOf[T any]() openai.FunctionParameters {
	return SchemaOfType(reflect.TypeFor[T]())
}

// SchemaOfType 从 reflect.Type 生成 JSON Schema（AddTool 内部用）。
func SchemaOfType(t reflect.Type) openai.FunctionParameters {
	r := jsonschema.Reflector{
		DoNotReference:            true,  // 内联，不生成 $ref（strict 模式不认）
		AllowAdditionalProperties: false, // strict 模式要求 additionalProperties:false
	}

	b, err := json.Marshal(r.Reflect(reflect.New(t).Interface()))
	if err != nil {
		panic("tools: 生成 schema 失败(" + t.String() + "): " + err.Error())
	}

	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		panic("tools: schema 解析失败(" + t.String() + "): " + err.Error())
	}
	delete(m, "$schema") // OpenAI 不认这个 key
	return openai.FunctionParameters(m)
}

// funcName 取函数全名最后一段：
// "gin-learn/internal/agent/tools.ReadFile" → "ReadFile"
func funcName(fn any) string {
	fv := reflect.ValueOf(fn)
	if !fv.IsValid() || fv.Kind() != reflect.Func {
		return ""
	}
	f := runtime.FuncForPC(fv.Pointer())
	if f == nil {
		return ""
	}
	full := f.Name()
	if _, after, ok := strings.CutLast(full, "."); ok {
		return after
	}
	return full
}
