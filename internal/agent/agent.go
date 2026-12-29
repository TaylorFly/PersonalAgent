package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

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

// RunSpec 一次对话需要的东西。
//
// prompts 有两个来源，二选一：
//   - Store：历史从库里现取，按摘要 + 水位线拼装，每步之前可以压缩（正常对话）
//   - Prompts：直接用现成的消息，不压缩（整理记忆这种一次性任务）
type RunSpec struct {
	BotID        int64
	Reg          *tools.Registry
	Instructions string // 本轮工具说明，随对话上下文一起重建，不写入历史

	Store    Store          // 历史来源，可为 nil
	Memory   MemorySnapshot // 用户级记忆快照，跨会话共享
	Question string         // 本次提问，配合 Store 使用

	Prompts []Prompt // Store 为 nil 时直接用它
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

// Complete 是一次性的普通补全：不带工具、不跑循环。给摘要这类辅助任务用。
func (a *Agent) Complete(ctx context.Context, system, user string, maxTokens int) (string, error) {
	resp, err := a.client.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
		Model:               a.credential.Model,
		Messages:            []openai.ChatCompletionMessageParamUnion{openai.SystemMessage(system), openai.UserMessage(user)},
		MaxCompletionTokens: openai.Int(int64(maxTokens)),
	})
	if err != nil {
		return "", err
	}
	if len(resp.Choices) == 0 {
		return "", errors.New("模型没有返回内容")
	}
	return resp.Choices[0].Message.Content, nil
}

// 最多几轮工具调用（防止模型反复调同一个工具烧钱）
const maxSteps = 100

// Run 跑一轮完整对话：模型要调工具就执行并把结果回填，直到它给出最终回答。
func (a *Agent) Run(ctx context.Context, runSpec RunSpec, emit Emit) error {
	botID := runSpec.BotID
	reg := runSpec.Reg

	if err := ctx.Err(); err != nil {
		return fail(emit, err, botID)
	}

	prompts := runSpec.Prompts
	if runSpec.Store != nil {
		summary, items, err := runSpec.Store.Load(ctx)
		if err != nil {
			return fail(emit, err, botID)
		}
		prompts = runSpec.messages(summary, items, runSpec.Question)
	}

	for step := range maxSteps {
		if err := ctx.Err(); err != nil {
			return fail(emit, err, botID)
		}

		// 每步之前给压缩一次机会：真正堆上下文的是循环里的工具结果
		next, err := a.compact(ctx, runSpec, prompts)
		if err != nil {
			return fail(emit, fmt.Errorf("%w: %v", ErrCompact, err), botID)
		}
		prompts = next

		slog.Debug("开始调用模型", "botID", botID, "model", a.credential.Model, "step", step+1)
		started := time.Now()
		resp, err := a.client.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
			Model:    a.credential.Model,
			Messages: prompts,
			Tools:    reg.ToolDefinitions(),
		})
		if err != nil {
			return fail(emit, fmt.Errorf("%w: %v", ErrLLM, err), botID)
		}
		if err := ctx.Err(); err != nil {
			return fail(emit, err, botID)
		}
		if len(resp.Choices) == 0 {
			return fail(emit, fmt.Errorf("%w: 模型没有返回 choices", ErrLLM), botID)
		}

		msg := resp.Choices[0].Message
		slog.Debug("模型调用完成", "botID", botID, "model", a.credential.Model, "step", step+1, "duration", time.Since(started), "toolCalls", len(msg.ToolCalls))
		prompts = append(prompts, msg.ToParam()) // 回填 assistant（可能带 tool_calls）

		if len(msg.ToolCalls) == 0 {
			emit(core.NewAnswer(msg.Content, botID)) // 没有工具调用 = 最终回答
			return nil
		}

		for _, tc := range msg.ToolCalls {
			if err := ctx.Err(); err != nil {
				return fail(emit, err, botID)
			}
			emit(core.NewToolCall(tc, botID))
			started := time.Now()
			out, err := reg.Run(ctx, tc.Function.Name, json.RawMessage(tc.Function.Arguments))
			if ctxErr := ctx.Err(); ctxErr != nil {
				return fail(emit, ctxErr, botID)
			}

			if err != nil {
				slog.Warn("工具调用失败", "botID", botID, "tool", tc.Function.Name, "toolCallID", tc.ID, "duration", time.Since(started), "err", err)
				out = "ERROR: " + err.Error() // 错误回给模型，让它自己改
			} else {
				slog.Debug("工具调用完成", "botID", botID, "tool", tc.Function.Name, "toolCallID", tc.ID, "duration", time.Since(started))
			}
			emit(core.NewToolResult(tc.Function.Name, openai.ToolMessage(out, tc.ID), botID))
			// 进 prompt 的那份要截断（事件和库里保留全文），否则一次 ls 就能把上下文撑爆
			prompts = append(prompts, openai.ToolMessage(Truncate(out, ToolResultChars), tc.ID))
		}
	}
	// 跑满 maxSteps 都没给出最终回答：也要发一条终止事件，否则 SSE 永远收不了尾
	return fail(emit, errors.New("工具调用轮数超限"), botID)
}

// fail 先推一条 error 事件再返回错误：前端靠这条收尾（SSE 是常驻的，
// 没有终止事件就一直转圈），调用方靠返回值判断这一轮有没有成功。
func fail(emit Emit, err error, botID int64) error {
	emit(core.NewError(err, botID))
	return err
}
