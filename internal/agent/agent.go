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
	bus        *core.EventBus
}

func NewAgent(c *Credential, bus *core.EventBus) *Agent {
	client := openai.NewClient(
		option.WithBaseURL(c.BaseUrl),
		option.WithAPIKey(c.ApiKey),
	)
	return &Agent{c, &client, bus}
}

// 最多几轮工具调用（防止模型反复调同一个工具烧钱）
const maxSteps = 100

// Run 跑一轮完整对话：模型要调工具就执行并把结果回填，直到它给出最终回答。
func (a *Agent) Run(ctx context.Context, reg *tools.Registry, botID int64, prompts []Prompt) {

	publish := func(ev core.ChatEvent) {
		a.bus.Publish(botID, ev)
	}

	for range maxSteps {
		resp, err := a.client.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
			Model:    a.credential.Model,
			Messages: prompts,
			Tools:    reg.ToolDefinitions(),
		})
		if err != nil {
			publish(core.NewError(err, botID))
			return
		}
		if len(resp.Choices) == 0 {
			publish(core.NewError(errors.New("模型没有返回 choices"), botID))
			return
		}

		msg := resp.Choices[0].Message
		prompts = append(prompts, msg.ToParam()) // 回填 assistant（可能带 tool_calls）

		if len(msg.ToolCalls) == 0 {
			a.bus.Publish(botID, core.NewFinalOutput(msg.Content, botID)) // 没有工具调用 = 最终回答
			return
		}

		for _, tc := range msg.ToolCalls {
			publish(core.NewToolCall(tc, botID))
			out, err := reg.Run(ctx, tc.Function.Name, json.RawMessage(tc.Function.Arguments))

			if err != nil {
				out = "ERROR: " + err.Error() // 错误回给模型，让它自己改
			}
			a.bus.Publish(botID, core.NewToolResponse(out, tc.ID, tc.Function.Name, botID))
			prompts = append(prompts, openai.ToolMessage(out, tc.ID))
		}
	}
	// 跑满 maxSteps 都没给出最终回答：也要发一条终止事件，否则 SSE 永远收不了尾
	a.bus.Publish(botID, core.NewError(errors.New("工具调用轮数超限"), botID))
}
