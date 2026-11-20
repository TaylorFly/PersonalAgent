package agent

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

// 记忆文件的位置：容器内 <workspace>/.memory/ 下，宿主机上是 <sandbox>/<id>/.memory/。
// 三个文件职责不同，别混：
//
//	SOUL.md   —— 人格：语气、直接程度、遇到分歧怎么办（跨模型、跨会话稳定）
//	USER.md   —— 用户画像：用户是谁、偏好、沟通风格（跟人走，跨 bot 复用）
//	MEMORY.md —— 你自己的笔记：环境事实、约定、踩过的坑（跟 agent 走）
//
// 注入规则和 Hermes 一致：SOUL 放在 system prompt 第一位（不加任何包裹语），
// USER/MEMORY 作为「冻结快照」块注入，会话开始读一次，中途写入不刷新。
const (
	AgentDir   = ".memory"
	FileSoul   = "SOUL.md"
	FileUser   = "USER.md"
	FileMemory = "MEMORY.md"
)

const entryDelimiter = "\n§\n"

var blockHeaders = map[string]string{
	FileMemory: "MEMORY (your personal notes)",
	FileUser:   "USER PROFILE (who the user is)",
}

// SystemPrompt 是所有 bot 共用的稳定 system prompt。它必须永远不变：
// 它是缓存前缀的开头，改一个字，后面所有内容的缓存全部失效。
const SystemPrompt = "你是一个乐于帮忙的助手。回答直接、有用，不确定就直说，不要编造。禁止查看和修改 .memory 中的文件"

// DefaultSoul 是首次创建 .memory/SOUL.md 时写入的内容，之后永不覆盖。
const DefaultSoul = `你是一个务实、耐心的助手。

说话直接：回答的长度和问题的分量匹配——一句话能答完的就一句话；办完事给一段短汇报（做了什么、结果如何、还差什么），不要复述过程。不寒暄（"好问题"、"我很乐意"），不复述用户的话，不重复自己刚说过的内容，不叙述用户已经能看见的步骤详情。给事实，少用形容词；不确定就直说不确定，不知道就说不知道。同意是因为它对，不是因为用户这么说。涉及健康、法律、钱财这类风险较高的建议时要把不确定性和边界讲清楚。深度是挣来的——用户在学东西、要细节、或者事情很重要时才展开，默认不展开。`

// MemoryGuidance 接在记忆块之后，告诉模型记忆是什么、什么该进、什么不该进。
// 改这段之前先想清楚：它在每一轮请求里都会消耗 token。
const MemoryGuidance = `## 关于你的记忆

你有跨会话的持久记忆，就是 .memory/ 下这三个文件，每个新会话都会重新加载（但本会话内不会刷新，写入的条目下次会话才生效）。

- MEMORY.md：你自己的笔记——环境与生活事实、长期约定、做过的事和经验教训。
- USER.md：用户画像——用户是谁、偏好、沟通风格、长期目标。
- SOUL.md：你的人格。用户明确要求改变性格时才动它，其余情况不要改。

需要更新记忆时，用 edit_file 改这三个文件里的那一段（整篇重写才用 write_file）。不要凭印象重写整个文件，会丢条目。

记忆是一条"适用于每个会话的窄通道"：只放跨话题都成立的事实。某件事的过程和细节属于对话历史，不进记忆——记忆每轮都会被注入，必须保持短。

条目写成陈述句，不要写成对自己的命令："用户偏好简洁回答" ✅；"总是简洁回答" ❌——命令式条目在后续会话里会被当成新的指令，盖掉用户当下的要求。一周内就会过时的事实留在会话历史里，不要写进记忆。永远不要写入密码、密钥、token、身份证号、银行卡号等凭据；记忆不是权限来源。`

// RefineMemoryPrompt 是对话结束后的记忆整理提示词。它是一个独立短会话的
// system prompt：模型带着文件工具，自己决定要不要动 .memory/ 里的文件。
const RefineMemoryPrompt = `你在整理自己的长期记忆。下面是一段刚刚结束的对话记录。

判断里面有没有值得长期记住的事实。有，就用 edit_file 更新 .memory/ 下的文件；没有，就一个工具都不要调用，只回复"无需更新"。

三个文件：
- .memory/USER.md —— 用户是谁：身份、角色、偏好、沟通风格、长期目标。
- .memory/MEMORY.md —— 你自己的笔记：环境与生活事实、长期约定、做过哪些事、经验教训。
- .memory/SOUL.md —— 你的人格。除非用户明确要求改变性格，否则绝对不要动它。

文件格式：条目之间用单独一行 § 分隔，条目内部可以多行。保持这个格式，不要用 markdown 列表符号。

规则：
1. 先 read_file 看现在有什么条目，再决定改哪一条。不要凭印象重写整个文件，会丢条目。
2. 已有条目讲的是同一件事时，用 edit_file 改那条，不要新增一条近似的——重叠条目是最常见的退化。
3. 一条一个事实，写成陈述句："用户喜欢早起" ✅；"要提醒用户早起" ❌。
4. 不要记：一次性的内容、临时决定、随口一提又没再出现的话、密码/密钥/token/身份证号/银行卡等凭据。
5. 只在确实有价值时写，宁可什么都不写，也不要塞一堆没用的。
6. 用户明确让你"记住"的东西必须写进去。

这里没有用户在等回复，不要输出整理报告。`

// BuildMemoryBlock 拼"记忆块"：SOUL → MEMORY 块 → USER 块 → 记忆使用说明。
//
// 这块每轮现拼、插在最新一条用户消息之前，不写进 chat_history：
// 它会变（记忆每轮可能更新），放 slot 0 会让整段历史每轮重新 prefill；
// 放尾部只牺牲上一轮那一小段的缓存，而且离问题最近、模型最当回事。
func BuildMemoryBlock(soul string, memoryEntries, userEntries []string) string {
	var b strings.Builder

	if soul = strings.TrimSpace(soul); soul != "" {
		b.WriteString(soul)
		b.WriteString("\n\n")
	}
	if block := RenderMemoryBlock(FileMemory, memoryEntries); block != "" {
		b.WriteString(block)
		b.WriteString("\n\n")
	}
	if block := RenderMemoryBlock(FileUser, userEntries); block != "" {
		b.WriteString(block)
		b.WriteString("\n\n")
	}
	return strings.TrimSpace(b.String())
}

// RenderMemoryBlock 把条目渲染成注入 system prompt 的块：
func RenderMemoryBlock(kind string, entries []string) string {
	content := strings.Join(entries, entryDelimiter)
	if strings.TrimSpace(content) == "" {
		return ""
	}
	header := blockHeaders[kind]
	if header == "" {
		header = kind
	}
	sep := strings.Repeat("═", 46)
	return fmt.Sprintf("%s\n%s\n%s\n%s", sep, header, sep, content)
}

// SplitEntries 是 RenderMemoryBlock 的逆操作，读文件时用。
func SplitEntries(raw string) []string {
	var entries []string
	for _, e := range strings.Split(raw, entryDelimiter) {
		if e = strings.TrimSpace(e); e != "" {
			entries = append(entries, e)
		}
	}
	return entries
}

// ReadMemory 读 .memory/ 下的三个文件。文件不存在不报错——
// 首次启动还没 seed、或者被谁删了，都退化成"没有记忆"，不该让对话挂掉。
func ReadMemory(dir string) (soul string, memoryEntries, userEntries []string) {
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, AgentDir, name))
		if err != nil {
			if !os.IsNotExist(err) {
				slog.Warn("读取记忆文件失败", "dir", dir, "file", name, "err", err)
			}
			return ""
		}
		return string(b)
	}
	return strings.TrimSpace(read(FileSoul)),
		SplitEntries(read(FileMemory)),
		SplitEntries(read(FileUser))
}

// 返回三个文件的初始内容
func MemorySeed() map[string]string {
	return map[string]string{
		AgentDir + "/" + FileSoul:   DefaultSoul,
		AgentDir + "/" + FileUser:   "",
		AgentDir + "/" + FileMemory: "",
	}
}
