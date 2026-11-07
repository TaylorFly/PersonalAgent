package agent

import (
	"context"
	"encoding/json"
	"errors"
	"gin-learn/internal/agent/tools"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
)

type Prompt = openai.ChatCompletionMessageParamUnion

type Agent struct {
	credential *Credential
	client     *openai.Client
}

func NewAgent(c *Credential) *Agent {
	client := openai.NewClient(
		option.WithBaseURL(c.BaseUrl),
		option.WithAPIKey(c.ApiKey),
	)
	return &Agent{c, &client}
}

// 最多几轮工具调用（防止模型反复调同一个工具烧钱）
const maxSteps = 100

// Run 跑一轮完整对话：模型要调工具就执行并把结果回填，直到它给出最终回答。
func (a *Agent) Run(ctx context.Context, reg *tools.Registry, prompts []Prompt) (string, error) {
	for range maxSteps {
		resp, err := a.client.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
			Model:    a.credential.Model,
			Messages: prompts,
			Tools:    reg.ToolDefinitions(),
		})
		if err != nil {
			return "", err
		}
		if len(resp.Choices) == 0 {
			return "", errors.New("模型没有返回 choices")
		}

		msg := resp.Choices[0].Message
		prompts = append(prompts, msg.ToParam()) // 回填 assistant（可能带 tool_calls）

		if len(msg.ToolCalls) == 0 {
			return msg.Content, nil // 没有工具调用 = 最终回答
		}

		for _, tc := range msg.ToolCalls {
			out, err := reg.Run(ctx, tc.Function.Name, json.RawMessage(tc.Function.Arguments))
			if err != nil {
				out = "ERROR: " + err.Error() // 错误回给模型，让它自己改
			}
			prompts = append(prompts, openai.ToolMessage(out, tc.ID))
		}
	}
	return "", errors.New("工具调用轮数超限")
}
