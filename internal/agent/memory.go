package agent

import (
	"context"
	"errors"
	"strings"

	"gin-learn/internal/agent/core"
	"gin-learn/internal/agent/tools"

	"github.com/openai/openai-go/v3"
)

// RefineMemory 在对话结束后跑一次：让 agent 带着工具回顾这段对话，
// 自己判断有没有值得长期记住的事实——有就用 edit_file 写进 .memory/，
// 没有就什么都不做。
//
// 这是一次独立的短对话：事件全部丢弃，不写 chat_history、也不推给前端。
func (a *Agent) RefineMemory(ctx context.Context, reg *tools.Registry, botID int64, transcript string) error {
	if strings.TrimSpace(transcript) == "" {
		return nil
	}

	var runErr error
	a.Run(ctx, RunSpec{
		BotID: botID,
		Reg:   reg,
		Prompts: []Prompt{
			openai.SystemMessage(RefineMemoryPrompt),
			openai.UserMessage(transcript),
		},
	}, func(ev core.ChatEvent) {
		if ev.Type == core.EventError {
			runErr = errors.New(ev.Error)
		}
	})
	return runErr
}
