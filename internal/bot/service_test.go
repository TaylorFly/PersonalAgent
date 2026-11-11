package bot

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gin-learn/internal/agent"

	"github.com/openai/openai-go/v3"
)

func roles(prompts []agent.Prompt) []string {
	var out []string
	for _, p := range prompts {
		b, _ := json.Marshal(p)
		var m struct{ Role string }
		_ = json.Unmarshal(b, &m)
		out = append(out, m.Role)
	}
	return out
}

// 组装顺序：[一句话 system][历史...][记忆块 system][这次的问题]，
// 刚存进库的那条问题只出现一次。
func TestBuildPrompts(t *testing.T) {
	dir := t.TempDir()
	mem := filepath.Join(dir, agent.AgentDir)
	if err := os.MkdirAll(mem, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(mem, agent.FileSoul), []byte("你说话直接"), 0o644)
	os.WriteFile(filepath.Join(mem, agent.FileMemory), []byte("项目用 MySQL"), 0o644)
	os.WriteFile(filepath.Join(mem, agent.FileUser), []byte("用户偏好 Neovim"), 0o644)

	history := []agent.Prompt{
		openai.UserMessage("上一轮的问题"),
		openai.ChatCompletionMessageParamOfAssistant("上一轮的回答"),
		openai.UserMessage("这次的问题"), // StartAgent 已经把它写进 chat_history 了
	}

	got := buildPrompts(dir, "这次的问题", history)

	want := []string{"system", "user", "assistant", "system", "user"}
	if r := roles(got); !slices.Equal(r, want) {
		t.Fatalf("roles = %v, want %v", r, want)
	}

	var text strings.Builder
	for _, p := range got {
		b, _ := json.Marshal(p)
		var m struct{ Content string }
		_ = json.Unmarshal(b, &m)
		text.WriteString(m.Content + "\n")
	}
	if n := strings.Count(text.String(), "这次的问题"); n != 1 {
		t.Fatalf("问题出现了 %d 次，应该只有 1 次", n)
	}
	for _, want := range []string{"用户偏好 Neovim", "项目用 MySQL", "你说话直接"} {
		if !strings.Contains(text.String(), want) {
			t.Fatalf("记忆块里缺少 %q", want)
		}
	}
}

// 历史里混进旧的 system 行时，不能出现第三份 system。
func TestBuildPromptsDropsHistorySystem(t *testing.T) {
	history := []agent.Prompt{
		openai.UserMessage("上一轮的问题"),
		openai.SystemMessage("旧的系统提示词"), // 只可能来自脏数据
		openai.ChatCompletionMessageParamOfAssistant("上一轮的回答"),
		openai.UserMessage("这次的问题"),
	}

	got := buildPrompts(t.TempDir(), "这次的问题", history)

	var systems int
	var all strings.Builder
	for _, p := range got {
		if p.OfSystem != nil {
			systems++
		}
		b, _ := json.Marshal(p)
		var m struct{ Content string }
		_ = json.Unmarshal(b, &m)
		all.WriteString(m.Content + "\n")
	}

	if systems != 2 {
		t.Fatalf("system 消息 = %d 条, want 2（slot 0 + 记忆块）", systems)
	}
	if strings.Contains(all.String(), "旧的系统提示词") {
		t.Fatal("历史里的 system 行应该被丢掉")
	}
}
