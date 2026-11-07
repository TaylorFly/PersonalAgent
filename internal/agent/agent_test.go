package agent

import (
	"fmt"
	"gin-learn/internal/agent/tools"
	"testing"

	"github.com/openai/openai-go/v3"
)

func TestAgent(t *testing.T) {
	credential, _ := NewCredential()
	agent := NewAgent(credential)

	msgs := []Prompt{
		openai.SystemMessage("你是一个中文助手"),
		openai.UserMessage("写一个训练CIFAR10的神经网络,写即可，无需训练"),
	}
	resp, _ := agent.Run(msgs)
	fmt.Println(resp)
}

func TestJson(t *testing.T) {
	type IntentAnalysis struct {
		Category string   `json:"category" jsonschema_description:"意图分类，如咨询、投诉、退单"`
		Tags     []string `json:"tags"     jsonschema_description:"意图标签列表"`
		Urgent   bool     `json:"urgent"   jsonschema_description:"是否为紧急件"`
	}
	t.Log(tools.SchemaOf[IntentAnalysis]())
}
