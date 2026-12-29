package tools

import (
	"context"
	"errors"
	"testing"

	"gin-learn/internal/agent/sandbox"
)

func TestSandboxAcquisitionIsLazy(t *testing.T) {
	called := 0
	stopped := errors.New("test unavailable")
	r := NewLazySandboxRegistry(func(context.Context) (*sandbox.Docker, error) {
		called++
		return nil, stopped
	})
	if len(r.ToolDefinitions()) != 7 || called != 0 {
		t.Fatal("registering tools must not allocate a sandbox")
	}
	for _, name := range []string{"bash", "read_file", "write_file"} {
		_, err := r.Run(t.Context(), name, []byte(`{"path":"hello","command":"ls"}`))
		if !errors.Is(err, stopped) {
			t.Fatalf("%s did not reach the sandbox: %v", name, err)
		}
	}
}
