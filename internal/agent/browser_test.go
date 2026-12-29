package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"gin-learn/internal/agent/browser"
	"gin-learn/internal/agent/core"
	"gin-learn/internal/agent/tools"
	"github.com/openai/openai-go/v3"
)

type browserHistory struct{ Store }

func (browserHistory) Load(context.Context) (string, []Item, error) {
	return "", []Item{{ID: 1, Prompt: openai.UserMessage("previous question")}, {ID: 2, Prompt: openai.UserMessage("current question")}}, nil
}

func TestBrowserSharesToolLoop(t *testing.T) {
	var requests atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct{ Content string }
			Tools    []struct{ Function struct{ Name string } }
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		names := map[string]bool{}
		for _, tool := range req.Tools {
			names[tool.Function.Name] = true
		}
		if !names["local"] || !names["browser_open"] || names["browse_web"] {
			t.Errorf("unexpected tools %v", names)
		}
		var text strings.Builder
		for _, msg := range req.Messages {
			text.WriteString(msg.Content)
		}
		for _, want := range []string{"previous question", "current question", "Playwright", "HTTP 和 HTTPS"} {
			if !strings.Contains(text.String(), want) {
				t.Errorf("missing %q from conversation", want)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		switch requests.Add(1) {
		case 1:
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","tool_calls":[{"id":"1","type":"function","function":{"name":"local","arguments":"{}"}}]}}]}`)
		case 2:
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","tool_calls":[{"id":"2","type":"function","function":{"name":"browser_open","arguments":"{\"url\":\"https://docs.example/\"}"}},{"id":"3","type":"function","function":{"name":"local","arguments":"{}"}}]}}]}`)
		default:
			if strings.Count(text.String(), "local result") != 2 || !strings.Contains(text.String(), "page result") {
				t.Error("tools did not share context")
			}
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"done"}}]}`)
		}
	}))
	defer model.Close()
	reg := tools.NewRegistry().Add("local", "local", func(context.Context, struct{}) (string, error) { return "local result", nil })
	tools.RegisterBrowser(reg, func(_ context.Context, op browser.Action, value, ref string) (string, error) {
		if op != browser.ActionOpen || value != "https://docs.example/" {
			t.Errorf("unexpected browser action %q %q", op, value)
		}
		return "page result", nil
	})
	ag := NewAgent(&Credential{BaseUrl: model.URL, Model: "test", ApiKey: "test"})
	spec := RunSpec{Reg: reg, Store: browserHistory{}, Question: "current question", Instructions: BrowserCapabilities()}
	var answers []string
	err := ag.Run(t.Context(), spec, func(e core.ChatEvent) {
		if e.Type == core.EventAnswer {
			answers = append(answers, e.Answer)
		}
	})
	if err != nil || requests.Load() != 3 || len(answers) != 1 || answers[0] != "done" {
		t.Fatalf("err=%v requests=%d answers=%v", err, requests.Load(), answers)
	}
}
