package tools

import (
	"github.com/openai/openai-go/v3"
)

type Tools = []openai.ChatCompletionToolUnionParam

func Obj(props map[string]any, required ...string) openai.FunctionParameters {
	if required == nil {
		required = []string{}
	}
	return openai.FunctionParameters{
		"type":                 "object",
		"properties":           props,
		"required":             required,
		"additionalProperties": false,
	}
}

func Str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func Integer(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}
func Boolean(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}
func Enum(typ, desc string, vals ...string) map[string]any {
	return map[string]any{"type": typ, "description": desc, "enum": vals}
}

// 返回一个新的工具
func NewTool(name, desc string, props map[string]any, required ...string) openai.ChatCompletionToolUnionParam {
	return openai.ChatCompletionFunctionTool(openai.FunctionDefinitionParam{
		Name:        name,
		Description: openai.String(desc),
		Parameters:  Obj(props, required...),
	})
}
