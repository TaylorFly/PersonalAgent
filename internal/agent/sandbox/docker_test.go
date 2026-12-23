package sandbox

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestBuildRunArgs(t *testing.T) {
	defaultArgs := buildRunArgs("agent-sbx-1", "/tmp/ws", Options{})
	if slices.Contains(defaultArgs, "--runtime") {
		t.Fatalf("未配置 Runtime 时不应传入 --runtime: %v", defaultArgs)
	}
	for _, pair := range [][2]string{
		{"--memory", "512m"},
		{"--cpus", "1"},
		{"--pids-limit", "256"},
	} {
		idx := slices.Index(defaultArgs, pair[0])
		if idx < 0 || idx+1 >= len(defaultArgs) || defaultArgs[idx+1] != pair[1] {
			t.Fatalf("默认参数缺少 %s %s: %v", pair[0], pair[1], defaultArgs)
		}
	}

	gvisorArgs := buildRunArgs("agent-sbx-1", "/tmp/ws", Options{
		Runtime:   "runsc",
		Memory:    "1g",
		CPUs:      "2",
		PidsLimit: 128,
	})
	for _, pair := range [][2]string{
		{"--runtime", "runsc"},
		{"--memory", "1g"},
		{"--cpus", "2"},
		{"--pids-limit", "128"},
	} {
		idx := slices.Index(gvisorArgs, pair[0])
		if idx < 0 || idx+1 >= len(gvisorArgs) || gvisorArgs[idx+1] != pair[1] {
			t.Fatalf("gVisor 参数缺少 %s %s: %v", pair[0], pair[1], gvisorArgs)
		}
	}
}

func TestDockerTimeoutRestartsContainer(t *testing.T) {
	dir := t.TempDir()
	const cli = `#!/bin/sh
if [ "$1" = exec ]; then exec sleep 10; fi
echo "$@" > "$CALLS"
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(cli), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	calls := filepath.Join(dir, "calls")
	t.Setenv("CALLS", calls)

	box := &Docker{name: "test"}
	res, err := box.ExecWithStdin(t.Context(), "cat", []byte("test"), 200*time.Millisecond)
	if err != nil || !res.TimedOut {
		t.Fatalf("期望命令超时，得到 %+v, %v", res, err)
	}
	if data, err := os.ReadFile(calls); err != nil || string(data) != "restart -t 0 test\n" {
		t.Fatalf("超时后未重启容器: %q, %v", data, err)
	}
}

// SANDBOX_TEST_IMAGE=agent-sandbox:dev go test ./internal/agent/sandbox -run TestDockerStop
func TestDockerStop(t *testing.T) {
	image := os.Getenv("SANDBOX_TEST_IMAGE")
	if image == "" {
		t.Skip("设置 SANDBOX_TEST_IMAGE 以运行 Docker 集成测试")
	}
	box, err := Start(t.Context(), fmt.Sprintf("test-stop-%d", time.Now().UnixNano()), nil,
		Options{Image: image, BaseDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := box.Close(); err != nil {
			t.Error(err)
		}
	}()

	// 子进程脱离 shell 进程组，持锁写文件。下一次执行用非阻塞锁检测残留写进程。
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		res, err := box.Exec(ctx, `python3 -c '
import fcntl, os, time
os.setsid()
with open("shared", "a") as f:
    fcntl.flock(f, fcntl.LOCK_EX)
    while True:
        f.write("old")
        f.flush()
        time.sleep(0.05)
' & wait`, 30*time.Second)
		if err == nil {
			err = fmt.Errorf("写进程意外退出: %s", res.Text())
		}
		done <- err
	}()
	deadline := time.After(10 * time.Second)
	for {
		if info, err := os.Stat(filepath.Join(box.Workspace(), "shared")); err == nil && info.Size() > 0 {
			break
		}
		select {
		case err := <-done:
			t.Fatal(err)
		case <-deadline:
			t.Fatal("等待写进程启动超时")
		case <-time.After(20 * time.Millisecond):
		}
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("期望取消，得到 %v", err)
	}
	res, err := box.ExecWithStdin(t.Context(), `python3 -c '
import fcntl, sys
with open("shared", "r+") as f:
    fcntl.flock(f, fcntl.LOCK_EX | fcntl.LOCK_NB)
    f.truncate(0)
    f.write(sys.stdin.read())
' && cat shared`, []byte("new"), 5*time.Second)
	if err != nil || res.ExitCode != 0 || res.Stdout != "new" {
		t.Fatalf("停止后无法独占写入: %v, %s", err, res.Text())
	}
}
