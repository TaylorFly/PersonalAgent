package agent

import (
	"context"
	"testing"
	"time"

	"gin-learn/internal/agent/sandbox"
	"gin-learn/internal/agent/tools"

	"github.com/openai/openai-go/v3"
)

func TestAgent(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	cred, err := NewCredential()
	if err != nil {
		t.Fatal(err)
	}

	box, err := sandbox.Start(ctx, "test-1")
	if err != nil {
		t.Fatal(err)
	}
	defer box.Close()

	reg := tools.NewSandboxRegistry(box)
	agent := NewAgent(cred)

	reply, err := agent.Run(ctx, reg, []Prompt{
		openai.SystemMessage("你是一个中文助手"),
		openai.UserMessage("在 /workspace 写一个 hello.py，打印斐波那契前 10 项，然后跑给我看"),
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	t.Logf("AI: %s", reply)
}

func TestDocker(t *testing.T) {
	ctx := context.Background()
	sanbox, _ := sandbox.Start(ctx, "demo")
	defer sanbox.Close()
	res, _ := sanbox.Exec(ctx, "pwd", time.Second)
	t.Log("result: ", res)
}
