package agent

import (
	"context"
	"encoding/json"
	"errors"
	"gin-learn/internal/agent/core"
	"gin-learn/internal/agent/tools"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
)

type Prompt = openai.ChatCompletionMessageParamUnion

type Agent struct {
	credential *Credential
	client     *openai.Client
}

type Emit func(core.ChatEvent)

type RunSpec struct {
	BotID   int64
	Reg     *tools.Registry
	Prompts []Prompt
}

func NewAgent(c *Credential) *Agent {
	client := openai.NewClient(
		option.WithBaseURL(c.BaseUrl),
		option.WithAPIKey(c.ApiKey),
		// opencode zen 这类网关要求带会话 id，缺了直接 400 MissingSessionID。
		// 进程级随机串就够：它只是路由提示，不参与鉴权。
		option.WithHeader("x-opencode-session", newSessionID()),
	)
	return &Agent{c, &client}
}

// 最多几轮工具调用（防止模型反复调同一个工具烧钱）
const maxSteps = 100

// Run 跑一轮完整对话：模型要调工具就执行并把结果回填，直到它给出最终回答。
func (a *Agent) Run(ctx context.Context, runSpec RunSpec, emit Emit) {
	botID := runSpec.BotID
	prompts := runSpec.Prompts
	reg := runSpec.Reg

	for range maxSteps {
		resp, err := a.client.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
			Model:    a.credential.Model,
			Messages: prompts,
			Tools:    reg.ToolDefinitions(),
		})
		if err != nil {
			emit(core.NewError(err, botID))
			return
		}
		if len(resp.Choices) == 0 {
			emit(core.NewError(errors.New("模型没有返回 choices"), botID))
			return
		}

		msg := resp.Choices[0].Message
		prompts = append(prompts, msg.ToParam()) // 回填 assistant（可能带 tool_calls）

		if len(msg.ToolCalls) == 0 {
			emit(core.NewAnswer(msg.Content, botID)) // 没有工具调用 = 最终回答
			return
		}

		for _, tc := range msg.ToolCalls {
			emit(core.NewToolCall(tc, botID))
			out, err := reg.Run(ctx, tc.Function.Name, json.RawMessage(tc.Function.Arguments))

			if err != nil {
				out = "ERROR: " + err.Error() // 错误回给模型，让它自己改
			}
			emit(core.NewToolResult(tc.Function.Name, openai.ToolMessage(out, tc.ID), botID))
			prompts = append(prompts, openai.ToolMessage(out, tc.ID))
		}
	}
	// 跑满 maxSteps 都没给出最终回答：也要发一条终止事件，否则 SSE 永远收不了尾
	emit(core.NewError(errors.New("工具调用轮数超限"), botID))
}
