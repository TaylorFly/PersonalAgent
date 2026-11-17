// Package sandbox：一个会话一个 Docker 容器，所有命令都在里面跑。
package sandbox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	// Workspace 是容器内唯一可写的目录
	Workspace = "/workspace"

	// 默认值，实际取环境变量 SANDBOX_IMAGE / SANDBOX_DIR
	defaultImage   = "agent-sandbox:dev"
	defaultBaseDir = "data/sandboxes"

	defaultTimeout = 60 * time.Second
	maxOutput      = 32 << 10 // 给模型看的输出上限
)

// sandboxImage 是沙箱镜像名。默认 agent-sandbox:dev，构建见同目录 Dockerfile.agent。
func sandboxImage() string {
	return envOr("SANDBOX_IMAGE", defaultImage)
}

// baseDir 是宿主机上放所有会话 workspace 的目录。
// docker -v 要求宿主机路径是绝对路径，所以这里统一转成绝对路径。
func baseDir() (string, error) {
	dir := envOr("SANDBOX_DIR", defaultBaseDir)
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("解析 SANDBOX_DIR %q: %w", dir, err)
	}
	return abs, nil
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// Result 是一次命令执行的结果。
type Result struct {
	Stdout   string
	Stderr   string
	ExitCode int
	TimedOut bool
	Duration time.Duration
}

// Text 是回给模型的格式。
func (r Result) Text() string {
	if r.TimedOut {
		return "命令超时被终止"
	}
	out := fmt.Sprintf("exit_code: %d", r.ExitCode)
	if r.Stdout != "" {
		out += "\n--- stdout ---\n" + r.Stdout
	}
	if r.Stderr != "" {
		out += "\n--- stderr ---\n" + r.Stderr
	}
	if r.Stdout == "" && r.Stderr == "" {
		out += "\n（没有输出）"
	}
	return out
}

// Docker 是一个会话独占的容器。
type Docker struct {
	name   string
	hostWS string
	mu     sync.Mutex // 同一会话的命令串行执行
}

// Start 起一个新容器。sessionID 决定容器名和 workspace 目录。
// seed 是首次创建时写进 workspace 的文件（key 是相对 workspace 的路径，已存在的跳过、永不覆盖）。
func Start(ctx context.Context, sessionID string, seed map[string]string) (*Docker, error) {
	name := "agent-sbx-" + safeName(sessionID)
	base, err := baseDir()
	if err != nil {
		return nil, err
	}
	hostWS := filepath.Join(base, safeName(sessionID))

	if err := os.MkdirAll(hostWS, 0o777); err != nil {
		return nil, err
	}
	if err := seedAgentDir(hostWS, seed); err != nil {
		return nil, err
	}

	args := []string{
		"run", "-d", "--rm",
		"--name", name,
		"--network", "none", // 断网
		"--read-only", // 根文件系统只读
		"--tmpfs", "/tmp:rw,noexec,nosuid,size=64m",
		"--cap-drop", "ALL",
		"--security-opt", "no-new-privileges",
		"--user", "1000:1000", // 非 root
		"--workdir", Workspace,
		"-v", hostWS + ":" + Workspace + ":rw", // 唯一挂载点
		sandboxImage(), "sleep", "infinity",
	}
	if out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("启动沙箱失败: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return &Docker{name: name, hostWS: hostWS}, nil
}

// Workspace 是宿主机侧的 workspace 目录（想让别的进程读文件时用）。
func (d *Docker) Workspace() string { return d.hostWS }

// seedAgentDir 把初始文件（记忆文件）写进 workspace，容器内就是 /workspace/xxx，agent 自己能看能改。
// 已存在的文件跳过：容器的生命周期只有一轮对话，人格和记忆必须活在宿主机上。
func seedAgentDir(hostWS string, files map[string]string) error {
	if len(files) == 0 {
		return nil
	}
	for rel, content := range files {
		p := filepath.Join(hostWS, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o777); err != nil {
			return err
		}
		if _, err := os.Stat(p); err == nil {
			continue
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// Exec 在容器里执行一条命令。
func (d *Docker) Exec(ctx context.Context, command string, timeout time.Duration) (Result, error) {
	if timeout <= 0 {
		timeout = defaultTimeout
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// 用容器里的 timeout 终止命令，避免外层超时后进程残留
	script := fmt.Sprintf("timeout -k 2s %d bash -lc %s", int(timeout.Seconds()), quote(command))

	cmd := exec.CommandContext(ctx, "docker", "exec", "-i", "-w", Workspace, d.name, "sh", "-c", script)
	outW := &limitWriter{max: maxOutput}
	errW := &limitWriter{max: maxOutput}
	cmd.Stdout = outW
	cmd.Stderr = errW

	start := time.Now()
	err := cmd.Run()
	res := Result{Stdout: outW.String(), Stderr: errW.String(), Duration: time.Since(start)}

	var exitErr *exec.ExitError
	switch {
	case err == nil:
		res.ExitCode = 0
	case errors.As(err, &exitErr):
		res.ExitCode = exitErr.ExitCode()
		res.TimedOut = res.ExitCode == 124 // timeout 的约定
	default:
		return res, err
	}
	return res, nil
}

// ExecWithStdin 和 Exec 一样，但把 data 喂给命令的 stdin（写文件用）。
func (d *Docker) ExecWithStdin(ctx context.Context, command string, data []byte, timeout time.Duration) (Result, error) {
	if timeout <= 0 {
		timeout = defaultTimeout
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "docker", "exec", "-i", "-w", Workspace, d.name, "bash", "-lc", command)
	cmd.Stdin = bytes.NewReader(data)
	outW := &limitWriter{max: maxOutput}
	errW := &limitWriter{max: maxOutput}
	cmd.Stdout = outW
	cmd.Stderr = errW

	err := cmd.Run()
	res := Result{Stdout: outW.String(), Stderr: errW.String()}
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		res.ExitCode = exitErr.ExitCode()
	} else if err != nil {
		return res, err
	}
	return res, nil
}

// Close 删除容器。
func (d *Docker) Close() error {
	out, err := exec.Command("docker", "rm", "-f", d.name).CombinedOutput()
	if err != nil && !strings.Contains(string(out), "No such container") {
		return fmt.Errorf("删除容器失败: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Manager 保存 sessionID → 容器，避免每次请求都重建。
type Manager struct {
	mu sync.Mutex
	m  map[string]*Docker
}

func NewManager() *Manager { return &Manager{m: map[string]*Docker{}} }

func (m *Manager) Open(ctx context.Context, sessionID string) (*Docker, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if d, ok := m.m[sessionID]; ok {
		return d, nil
	}
	d, err := Start(ctx, sessionID, nil)
	if err != nil {
		return nil, err
	}
	m.m[sessionID] = d
	return d, nil
}

func (m *Manager) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, d := range m.m {
		_ = d.Close()
		delete(m.m, k)
	}
	return nil
}

// quote 把字符串安全地放进 shell 脚本（单引号包裹）。
func Quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func quote(s string) string { return Quote(s) }

func safeName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	if b.Len() == 0 {
		return "default"
	}
	return b.String()
}

// limitWriter 只保留前 max 字节（超过就丢掉，末尾加提示）。
type limitWriter struct {
	buf       bytes.Buffer
	max       int
	truncated bool
}

func (w *limitWriter) Write(p []byte) (int, error) {
	n := len(p)
	room := w.max - w.buf.Len()
	if room <= 0 {
		w.truncated = true
		return n, nil
	}
	if room < len(p) {
		p = p[:room]
		w.truncated = true
	}
	w.buf.Write(p)
	return n, nil
}

func (w *limitWriter) String() string {
	s := w.buf.String()
	if w.truncated {
		s += "\n... [输出过长已截断]"
	}
	return s
}
