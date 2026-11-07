package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"gin-learn/internal/agent/tools"
	"os"
	"strings"
	"time"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
)

type Prompt = openai.ChatCompletionMessageParamUnion

type Agent struct {
	credential *Credential
	client     *openai.Client
	registry   *tools.Registry
}

func NewAgent(c *Credential) *Agent {
	client := openai.NewClient(
		option.WithBaseURL(c.BaseUrl),
		option.WithAPIKey(c.ApiKey),
	)

	root := strings.TrimSpace(os.Getenv("AGENT_FILE_ROOT"))
	if root == "" {
		root = DefaultFileRoot
	}
	registry, err := tools.NewFileRegistry(root)
	if err != nil {
		panic(fmt.Sprintf("初始化文件工具失败: %v", err))
	}

	return &Agent{c, &client, registry}
}

// DefaultFileRoot 是文件工具允许读写的根目录，可用 AGENT_FILE_ROOT 覆盖。
// 注意：这个目录就是模型能看到的整个世界，别指向仓库本身，
// 否则模型能读到 .env（里面有 API key）。
const DefaultFileRoot = "/home/fly/test"

// 最大工具调用轮数：防止模型反复调同一个工具把钱烧光
const maxToolSteps = 20

func (agent *Agent) Run(prompts []Prompt) (string, error) {
	ctx, cancel := context.WithTimeout(
		context.Background(),
		90*time.Second, // 一次工具往返 = 两次请求，30s 不够
	)
	defer cancel()

	for range maxToolSteps {
		resp, err := agent.client.Chat.Completions.New(
			ctx,
			openai.ChatCompletionNewParams{
				Model:    agent.credential.Model,
				Messages: prompts,
				Tools:    agent.registry.ToolDefinitions(),
			},
		)
		if err != nil {
			return "", err
		}
		if len(resp.Choices) == 0 {
			return "", errors.New("模型没有返回 choices")
		}

		msg := resp.Choices[0].Message
		prompts = append(prompts, msg.ToParam())

		if len(msg.ToolCalls) == 0 {
			return msg.Content, nil
		}

		for _, tc := range msg.ToolCalls {
			out, err := agent.registry.Run(ctx, tc.Function.Name, json.RawMessage(tc.Function.Arguments))
			if err != nil {
				out = "ERROR: " + err.Error() // 错误也回给模型，让它自己纠正
			}
			prompts = append(prompts, openai.ToolMessage(out, tc.ID))
		}
	}

	return "", errors.New("工具调用轮数超限")
}
