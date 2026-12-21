package agent

import (
	"strings"
	"testing"
)

func TestBuildMemoryBlock(t *testing.T) {
	snap := MemorySnapshot{
		Soul: "保持直接。",
		Memory: []MemoryEntry{
			{ID: 1, Kind: MemoryKindMemory, Content: "生产库是 MySQL 8"},
			{ID: 2, Kind: MemoryKindMemory, Content: "部署用 Docker"},
		},
		User: []MemoryEntry{
			{ID: 3, Kind: MemoryKindUser, Content: "用户喜欢 Go"},
		},
	}

	got := BuildMemoryBlock(snap)
	soulIdx := strings.Index(got, "保持直接。")
	memIdx := strings.Index(got, "MEMORY (your personal notes)")
	userIdx := strings.Index(got, "USER PROFILE (who the user is)")
	if soulIdx < 0 || memIdx < 0 || userIdx < 0 {
		t.Fatalf("记忆块缺少必要段落:\n%s", got)
	}
	if !(soulIdx < memIdx && memIdx < userIdx) {
		t.Fatalf("段落顺序应为 SOUL -> MEMORY -> USER:\n%s", got)
	}
	if !strings.Contains(got, "生产库是 MySQL 8\n§\n部署用 Docker") {
		t.Fatalf("多条记忆应以 § 分隔:\n%s", got)
	}
}

func TestFormatRefineMemoryInput(t *testing.T) {
	snap := MemorySnapshot{
		Soul: "简洁回答",
		User: []MemoryEntry{
			{ID: 12, Kind: MemoryKindUser, Content: "喜欢早起"},
		},
	}
	got := FormatRefineMemoryInput(snap, "user: 我每天早上 6 点起床")
	for _, want := range []string{"简洁回答", "[#12] 喜欢早起", "（空）", "user: 我每天早上 6 点起床"} {
		if !strings.Contains(got, want) {
			t.Fatalf("整理输入缺少 %q:\n%s", want, got)
		}
	}
}
