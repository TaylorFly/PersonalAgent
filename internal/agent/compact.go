package agent

// 上下文压缩：每步模型调用前估一次大小，超阈值就把前半段压成摘要，
// 用 [system][摘要][记忆][最近的历史] 换掉当前 prompts。
//
// 这个文件从"怎么压"到"压完怎么拼"全包了，bot 只需要实现 Store 的两个方法：
// 历史从哪来、摘要存哪。agent 不碰数据库。

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/openai/openai-go/v3"
)

const (
	compactThresholdTokens = 200_000 // 估算超过这个就压
	compactKeepTokens      = 20_000  // 原样保留的尾巴
	compactSummaryTokens   = 2_000   // 摘要输出上限
	summaryToolChars       = 2_000   // 摘要输入里工具结果的截断长度
	ToolResultChars        = 4_000   // 发给模型的工具结果截断长度
)

// ErrCompact / ErrLLM 让调用方能区分失败原因（日志、告警、以后做重试策略）。
var (
	ErrCompact = errors.New("上下文压缩失败")
	ErrLLM     = errors.New("模型调用失败")
)

// Item 是历史里的一条消息。ID 只给 Store 用（这里是 chat_history.id），agent 不解释它。
type Item struct {
	ID     int64
	Prompt Prompt
}

// Store 是压缩需要的全部外部状态。
type Store interface {
	// Load 返回上次的摘要，以及水位线之后的历史（正序，最后一条是本次提问）。
	Load(ctx context.Context) (summary string, items []Item, err error)
	// Save 存摘要，并把水位线推到 keepFromID。
	Save(ctx context.Context, summary string, keepFromID int64, tokensBefore int) error
}

const compactSystemPrompt = `你是一个上下文压缩引擎。把对话记录压成一份结构化摘要，让另一个模型能接着干活。

严格用这个格式，每节都保留，空了写“无”：

## 目标
[用户想完成什么]

## 约束与偏好
- [用户提出的要求]

## 进展
### 已完成
- [x] [做完的事，写成过去时]

### 进行中
- [ ] [当前在做的事]

### 阻塞
- [没解决的问题，附原始错误信息]

## 关键决定
- **[决定]**：[为什么]

## 下一步
1. [接下来该做什么]

## 关键上下文
- [继续干活必须知道的事实、数值、路径]

规则：
- 原样保留文件路径、命令、错误串、标识符、数字，不许改写
- 已完成的动作写成过去时（“改了 go.mod”而不是“改 go.mod”），否则会被重做
- 用短句，不要叙述过程，不要提及这份摘要本身
- 明显过期的内容可以丢掉，仍然成立的事实必须保留`

// compact 是每步调用前的钩子：超阈值就压一次，返回换上的新 prompts。
func (a *Agent) compact(ctx context.Context, spec RunSpec, live []Prompt) ([]Prompt, error) {
	// 没有超过压缩的阈值，无需返回
	if spec.Store == nil || tokensOf(live) < compactThresholdTokens {
		return live, nil
	}

	previous, items, err := spec.Store.Load(ctx)
	if err != nil {
		return live, err
	}
	cut := cutIndex(items)
	if cut == 0 {
		return live, nil // 没有安全切点，等它再长一点
	}

	started := time.Now()
	slog.Debug("开始压缩上下文", "botID", spec.BotID, "messages", cut, "tokensBefore", tokensOf(live))
	summary, err := a.summarize(ctx, previous, items[:cut])
	if err != nil {
		return live, err
	}
	if err := spec.Store.Save(ctx, summary, items[cut].ID, tokensOf(live)); err != nil {
		return live, err
	}

	slog.Info("上下文压缩完成", "botID", spec.BotID, "messages", cut, "summaryChars", len([]rune(summary)), "tokensBefore", tokensOf(live), "duration", time.Since(started))
	return spec.messages(summary, items[cut:], ""), nil
}

// summarize 把一段对话压成摘要。previous 非空时是"合并更新"，不是重写。
func (a *Agent) summarize(ctx context.Context, previous string, items []Item) (string, error) {
	var b strings.Builder
	if previous != "" {
		b.WriteString("已有的摘要（仍然成立的要保留，过期的丢掉）：\n\n")
		b.WriteString(previous)
		b.WriteString("\n\n以下是新增的对话，请合并进上面的摘要：\n\n")
	} else {
		b.WriteString("以下是需要压缩的对话：\n\n")
	}

	// 拍平成文本，避免模型以为自己在继续对话
	for _, item := range items {
		role, content, calls := read(item.Prompt)
		switch {
		case role == "user":
			fmt.Fprintf(&b, "[用户]: %s\n\n", content)
		case role == "tool":
			fmt.Fprintf(&b, "[工具结果]: %s\n\n", Truncate(content, summaryToolChars))
		case len(calls) > 0:
			fmt.Fprintf(&b, "[助手调用工具]: %s\n\n", strings.Join(calls, "; "))
		case content != "":
			fmt.Fprintf(&b, "[助手]: %s\n\n", content)
		}
	}

	summary, err := a.Complete(ctx, compactSystemPrompt, b.String(), compactSummaryTokens)
	if err != nil {
		return "", err
	}
	if summary = strings.TrimSpace(summary); summary == "" {
		return "", errors.New("摘要为空")
	}
	return summary, nil
}

// cutIndex 从最新一条往回凑够保留预算，返回"从这里开始原样发送"的下标。
// 0 表示整段都该保留（历史还不够长）。
func cutIndex(items []Item) int {
	keep := 0
	for i := len(items) - 1; i >= 0; i-- {
		keep += tokensOf([]Prompt{items[i].Prompt})
		if keep < compactKeepTokens {
			continue
		}
		// 不能把工具结果和它的 tool_call 拆开：切点落在 tool 上就往前挪
		for i > 0 && isTool(items[i].Prompt) {
			i--
		}
		return i
	}
	return 0
}

// read 取出消息的角色、正文和工具调用摘要（"name(args)"）。
func read(p Prompt) (role, content string, calls []string) {
	switch {
	case p.OfUser != nil:
		return "user", p.OfUser.Content.OfString.Value, nil
	case p.OfAssistant != nil:
		role = "assistant"
		content = p.OfAssistant.Content.OfString.Value
		for _, call := range p.OfAssistant.ToolCalls {
			if call.OfFunction != nil {
				calls = append(calls, call.OfFunction.Function.Name+"("+call.OfFunction.Function.Arguments+")")
			}
		}
		return
	case p.OfTool != nil:
		return "tool", p.OfTool.Content.OfString.Value, nil
	}
	return "", "", nil
}

func isTool(p Prompt) bool { return p.OfTool != nil }

// tokensOf 粗估一组 prompts 的 token 数。不追求精确：阈值有 20% 余量。
func tokensOf(prompts []Prompt) int {
	total := 0
	for _, p := range prompts {
		role, content, calls := read(p)
		if role == "" {
			continue
		}
		total += tokens(content) + 4
		for _, call := range calls {
			total += tokens(call) + 4
		}
	}
	return total
}

// tokens 粗估 token：中日韩按 1 字 1 个，其余按 4 字符 1 个。
func tokens(s string) int {
	cjk, other := 0, 0
	for _, r := range s {
		if r > 0x2E80 {
			cjk++
		} else {
			other++
		}
	}
	return cjk + other/4
}

// Truncate 留头留尾，中间标记省略。尾巴常常是报错，只留头会丢关键信息。
func Truncate(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	head, tail := limit*3/4, limit/4
	return string(r[:head]) + fmt.Sprintf("\n…（省略 %d 字）…\n", len(r)-limit) + string(r[len(r)-tail:])
}

// messages 组装一次请求：
//
//	[system][摘要][历史][记忆块][当前时间][提问]
//
// question 非空表示这是第一轮：最后一条历史就是刚才的提问，挪到尾部，
// 这样前面整段是可缓存的纯追加前缀。question 为空表示压缩后重建，
// 顺序必须原样保留（工具调用和它的结果不能插进别的东西）。
func (spec RunSpec) messages(summary string, items []Item, question string) []Prompt {
	prompts := []Prompt{openai.SystemMessage(SystemPrompt)}

	// 被压掉的那段用一份摘要顶上，位置必须和它替代的内容一致
	if summary != "" {
		prompts = append(prompts, openai.UserMessage("以下是更早对话的压缩摘要，当作已知背景，不要复述，也不要提起这份摘要：\n\n"+summary))
	}

	n := len(items)
	if question != "" && n > 0 {
		n--
	}
	for _, item := range items[:n] {
		if item.Prompt.OfSystem == nil { // system 只由开头和记忆块提供
			prompts = append(prompts, item.Prompt)
		}
	}

	if block := BuildMemoryBlock(spec.Memory); block != "" {
		prompts = append(prompts, openai.SystemMessage(block))
	}

	if spec.Instructions != "" {
		prompts = append(prompts, openai.SystemMessage(spec.Instructions))
	}

	// 当前时间每分钟都变，放尾部：塞进缓存前缀里等于每轮都让缓存失效
	prompts = append(prompts, openai.SystemMessage("当前时间："+nowLine()))
	if question != "" {
		prompts = append(prompts, openai.UserMessage(question))
	}
	return prompts
}

// nowLine 给模型看的当前时间，带星期和时区。
func nowLine() string {
	now := time.Now()
	week := [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}[now.Weekday()]
	return now.Format("2006-01-02 15:04") + " " + week + " " + now.Format("Z07:00")
}
