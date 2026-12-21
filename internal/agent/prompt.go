package agent

import (
	"fmt"
	"strings"
)

// 长期记忆按 user_id 持久化在 MySQL，跨会话（bot）共享，不再放入沙箱数据卷：
//
//	SOUL   —— 人格：语气、直接程度、遇到分歧怎么办（单份文本，未自定义时使用 DefaultSoul）
//	USER   —— 用户画像：用户是谁、偏好、沟通风格、长期目标（按条目存储）
//	MEMORY —— 助手笔记：环境与生活事实、长期约定、踩过的坑（按条目存储）
//
// 注入规则和 Hermes 一致：SOUL 放在记忆块首位（不加任何包裹语），
// MEMORY / USER 作为「冻结快照」块注入，会话开始读一次，中途写入不刷新。
const (
	MemoryKindSoul   = "soul"
	MemoryKindUser   = "user"
	MemoryKindMemory = "memory"
)

// MemoryEntry 是一条结构化的长期记忆。
type MemoryEntry struct {
	ID      int64
	Kind    string
	Content string
}

// MemorySnapshot 是一轮对话或记忆整理开始前加载的只读记忆快照。
type MemorySnapshot struct {
	Soul   string
	User   []MemoryEntry
	Memory []MemoryEntry
}

const entryDelimiter = "\n§\n"

var blockHeaders = map[string]string{
	MemoryKindMemory: "MEMORY (your personal notes)",
	MemoryKindUser:   "USER PROFILE (who the user is)",
}

// SystemPrompt 是所有 bot 共用的稳定 system prompt。它必须永远不变：
// 它是缓存前缀的开头，改一个字，后面所有内容的缓存全部失效。
const SystemPrompt = "你是一个乐于帮忙的助手。回答直接、有用，不确定就直说，不要编造。"

// DefaultSoul 是用户尚未自定义 SOUL 时使用的默认人格设定。
const DefaultSoul = `你是一个务实、耐心的助手。

说话直接：回答的长度和问题的分量匹配——一句话能答完的就一句话；办完事给一段短汇报（做了什么、结果如何、还差什么），不要复述过程。不寒暄（"好问题"、"我很乐意"），不复述用户的话，不重复自己刚说过的内容，不叙述用户已经能看见的步骤详情。给事实，少用形容词；不确定就直说不确定，不知道就说不知道。同意是因为它对，不是因为用户这么说。涉及健康、法律、钱财这类风险较高的建议时要把不确定性和边界讲清楚。深度是挣来的——用户在学东西、要细节、或者事情很重要时才展开，默认不展开。`

// RefineMemoryPrompt 是对话结束后的记忆整理提示词。它是一个独立短会话的
// system prompt：模型只携带宿主侧的记忆工具，直接增删改 MySQL 中的用户级记忆。
const RefineMemoryPrompt = `你在整理这位用户的跨会话长期记忆。下面会给出当前的 SOUL、已有记忆条目（每条带有 [#id] 编号）以及刚刚结束的对话记录。

判断对话里有没有值得长期记住的新事实，或需要修正/删除的过时条目。有，就调用记忆工具更新；没有，就一个工具都不要调用，只回复"无需更新"。

记忆分类与工具：
- kind="user"（用户画像）：用户是谁、身份、角色、偏好、沟通风格、长期目标。
- kind="memory"（你的笔记）：环境与生活事实、长期约定、做过哪些事、经验教训。
- add_memory：新增一条事实。
- update_memory：根据 [#id] 修改已有条目。
- delete_memory：根据 [#id] 删除已过时、失效或错误的条目。
- update_soul：更新你的人格设定（SOUL）。除非用户明确要求改变性格或说话风格，否则绝对不要调用它。

规则：
1. 先对照下面已有的 [#id] 条目再决定操作。已有条目讲的是同一件事时，用 update_memory 改那条，不要重复 add_memory——重叠条目是最常见的退化。
2. 一条一个事实，写成陈述句："用户喜欢早起" ✅；"要提醒用户早起" ❌。不要使用 markdown 列表符号。
3. 不要记：一次性的内容、临时决定、随口一提又没再出现的话、密码/密钥/token/身份证号/银行卡等凭据。
4. 只在确实有价值时写，宁可什么都不写，也不要塞一堆没用的。
5. 用户明确让你"记住"的东西必须写进去。

这里没有用户在等回复，不要输出整理报告。`

// BuildMemoryBlock 拼"记忆块"：SOUL → MEMORY 块 → USER 块。
//
// 这块每轮现拼、插在最新一条用户消息之前，不写进 chat_history：
// 它会变（记忆每轮可能更新），放 slot 0 会让整段历史每轮重新 prefill；
// 放尾部只牺牲上一轮那一小段的缓存，而且离问题最近、模型最当回事。
func BuildMemoryBlock(snap MemorySnapshot) string {
	var b strings.Builder

	if soul := strings.TrimSpace(snap.Soul); soul != "" {
		b.WriteString(soul)
		b.WriteString("\n\n")
	}
	if block := RenderMemoryBlock(MemoryKindMemory, entryContents(snap.Memory)); block != "" {
		b.WriteString(block)
		b.WriteString("\n\n")
	}
	if block := RenderMemoryBlock(MemoryKindUser, entryContents(snap.User)); block != "" {
		b.WriteString(block)
		b.WriteString("\n\n")
	}
	return strings.TrimSpace(b.String())
}

// RenderMemoryBlock 把条目渲染成注入 system prompt 的块。
func RenderMemoryBlock(kind string, entries []string) string {
	cleaned := make([]string, 0, len(entries))
	for _, e := range entries {
		if e = strings.TrimSpace(e); e != "" {
			cleaned = append(cleaned, e)
		}
	}
	content := strings.Join(cleaned, entryDelimiter)
	if content == "" {
		return ""
	}
	header := blockHeaders[kind]
	if header == "" {
		header = kind
	}
	sep := strings.Repeat("═", 46)
	return fmt.Sprintf("%s\n%s\n%s\n%s", sep, header, sep, content)
}

// FormatRefineMemoryInput 把当前记忆快照（带 [#id]）与近期对话记录拼成记忆整理任务的输入。
func FormatRefineMemoryInput(snap MemorySnapshot, transcript string) string {
	var b strings.Builder

	b.WriteString("## 当前 SOUL\n")
	if soul := strings.TrimSpace(snap.Soul); soul != "" {
		b.WriteString(soul)
	} else {
		b.WriteString("（无）")
	}

	b.WriteString("\n\n## 当前 USER 条目（kind=\"user\"）\n")
	writeNumberedEntries(&b, snap.User)

	b.WriteString("\n\n## 当前 MEMORY 条目（kind=\"memory\"）\n")
	writeNumberedEntries(&b, snap.Memory)

	b.WriteString("\n\n## 近期对话记录\n")
	b.WriteString(strings.TrimSpace(transcript))
	return b.String()
}

func writeNumberedEntries(b *strings.Builder, entries []MemoryEntry) {
	written := 0
	for _, e := range entries {
		content := strings.TrimSpace(e.Content)
		if content == "" {
			continue
		}
		if written > 0 {
			b.WriteByte('\n')
		}
		fmt.Fprintf(b, "[#%d] %s", e.ID, content)
		written++
	}
	if written == 0 {
		b.WriteString("（空）")
	}
}

func entryContents(entries []MemoryEntry) []string {
	if len(entries) == 0 {
		return nil
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if c := strings.TrimSpace(e.Content); c != "" {
			out = append(out, c)
		}
	}
	return out
}
