package tools

import (
	"context"
	"testing"

	"gin-learn/internal/agent/browser"
)

func TestRegisterBrowser(t *testing.T) {
	r := NewRegistry()
	var called browser.Action
	RegisterBrowser(r, func(_ context.Context, action browser.Action, _, _ string) (string, error) {
		called = action
		return "", nil
	})
	if len(r.ToolDefinitions()) != 11 {
		t.Fatal("unexpected tools")
	}
	for _, name := range []string{"browser_open", "browser_snapshot", "browser_follow", "browser_scroll", "browser_close", "browser_click", "browser_fill", "browser_press", "browser_select", "browser_wait", "browser_back"} {
		called = ""
		if _, err := r.Run(t.Context(), name, nil); err != nil {
			t.Errorf("%s: %v", name, err)
		} else if "browser_"+string(called) != name {
			t.Errorf("%s dispatched %q", name, called)
		}
	}
}
