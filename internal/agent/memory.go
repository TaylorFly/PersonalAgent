package agent

import (
	"context"
	"strings"

	"gin-learn/internal/agent/core"
	"gin-learn/internal/agent/tools"

	"github.com/openai/openai-go/v3"
)

// RefineMemory 在对话结束后跑一次：让 agent 带着宿主侧记忆工具回顾这段对话，
// 结合当前已有记忆快照（带 [#id]）决定是否增删改——没有值得记住的就什么都不做。
//
// 这是一次独立的短对话：事件全部丢弃，不写 chat_history、也不推给前端。
func (a *Agent) RefineMemory(ctx context.Context, reg *tools.Registry, botID int64, snap MemorySnapshot, transcript string) error {
	if strings.TrimSpace(transcript) == "" {
		return nil
	}

	// 事件全丢弃：这是后台任务，不写 chat_history、也不推给前端
	return a.Run(ctx, RunSpec{
		BotID: botID,
		Reg:   reg,
		Prompts: []Prompt{
			openai.SystemMessage(RefineMemoryPrompt),
			openai.UserMessage(FormatRefineMemoryInput(snap, transcript)),
		},
	}, func(core.ChatEvent) {})
}
