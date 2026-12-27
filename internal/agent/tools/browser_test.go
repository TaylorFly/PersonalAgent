package tools

import "testing"

func TestRegisterBrowser(t *testing.T) {
	r := NewRegistry()
	RegisterBrowser(r, nil)
	if len(r.ToolDefinitions()) != 11 {
		t.Fatal("unexpected tools")
	}
	for _, name := range []string{"browser_open", "browser_snapshot", "browser_follow", "browser_scroll", "browser_close", "browser_click", "browser_fill", "browser_press", "browser_select", "browser_wait", "browser_back"} {
		if !r.Has(name) {
			t.Errorf("missing %s", name)
		}
	}
}
