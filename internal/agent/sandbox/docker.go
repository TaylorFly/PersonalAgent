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
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// Workspace 是容器内唯一可写的目录
	Workspace = "/workspace"

	defaultImage     = "agent-sandbox:dev"
	defaultBaseDir   = "data/sandboxes"
	defaultMemory    = "512m"
	defaultCPUs      = "1"
	defaultPidsLimit = 256
	defaultTimeout   = 60 * time.Second
	maxOutput        = 32 << 10 // 给模型看的输出上限
)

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
	var b strings.Builder
	fmt.Fprintf(&b, "exit_code: %d", r.ExitCode)
	if r.Stdout != "" {
		b.WriteString("\n--- stdout ---\n")
		b.WriteString(r.Stdout)
	}
	if r.Stderr != "" {
		b.WriteString("\n--- stderr ---\n")
		b.WriteString(r.Stderr)
	}
	if r.Stdout == "" && r.Stderr == "" {
		b.WriteString("\n（没有输出）")
	}
	return b.String()
}

// Docker 是一个会话独占的容器。
type Docker struct {
	name   string
	hostWS string
	mu     sync.Mutex // 同一会话的命令串行执行
}

// Options 控制容器镜像、运行时、资源配额与宿主机工作区根目录，留空时回退默认值。
type Options struct {
	Image     string
	BaseDir   string
	Runtime   string // 可选：填 "runsc" 启用 gVisor，留空使用 Docker 默认运行时
	Memory    string
	CPUs      string
	PidsLimit int
}

func (o Options) image() string {
	if o.Image != "" {
		return o.Image
	}
	return defaultImage
}

func (o Options) baseDir() string {
	if o.BaseDir != "" {
		return o.BaseDir
	}
	return defaultBaseDir
}

func (o Options) runtime() string { return strings.TrimSpace(o.Runtime) }

func (o Options) memory() string {
	if m := strings.TrimSpace(o.Memory); m != "" {
		return m
	}
	return defaultMemory
}

func (o Options) cpus() string {
	if c := strings.TrimSpace(o.CPUs); c != "" {
		return c
	}
	return defaultCPUs
}

func (o Options) pidsLimit() int {
	if o.PidsLimit > 0 {
		return o.PidsLimit
	}
	return defaultPidsLimit
}

// Start 起一个新容器。sessionID 决定容器名和宿主机 workspace 目录。
// seed 是首次创建时写进 workspace 的文件（key 为相对路径，已存在的跳过、永不覆盖）。
func Start(ctx context.Context, sessionID string, seed map[string]string, opts Options) (*Docker, error) {
	hostWS, err := workspacePath(opts.baseDir(), sessionID) // 宿主机侧的工作区目录
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(hostWS, 0o777); err != nil {
		return nil, err
	}
	if err := seedDir(hostWS, seed); err != nil {
		return nil, err
	}

	name := containerName(sessionID)
	// 启动前清理同名残留容器，避免服务异常重启后 docker run 报名称冲突
	_ = exec.CommandContext(ctx, "docker", "rm", "-f", name).Run()

	args := buildRunArgs(name, hostWS, opts)
	if out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("启动沙箱失败: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return &Docker{name: name, hostWS: hostWS}, nil
}

func buildRunArgs(name, hostWS string, opts Options) []string {
	args := []string{"run", "-d", "--rm"}
	if rt := opts.runtime(); rt != "" {
		args = append(args, "--runtime", rt)
	}
	args = append(args,
		"--name", name,
		"--read-only",
		"--tmpfs", "/tmp:rw,noexec,nosuid,size=64m",
		"--cap-drop", "ALL",
		"--security-opt", "no-new-privileges",
		"--memory", opts.memory(),
		"--cpus", opts.cpus(),
		"--pids-limit", strconv.Itoa(opts.pidsLimit()),
		"--user", "1000:1000",
		"--workdir", Workspace,
		"-v", hostWS+":"+Workspace+":rw",
		opts.image(), "sleep", "infinity",
	)
	return args
}

// Workspace 返回宿主机侧的 workspace 路径。
func (d *Docker) Workspace() string { return d.hostWS }

// Exec 在容器里执行一条命令。
func (d *Docker) Exec(ctx context.Context, command string, timeout time.Duration) (Result, error) {
	return d.run(ctx, command, nil, timeout)
}

// ExecWithStdin 在容器里执行命令，并把 data 作为标准输入（用于安全写入文件内容）。
func (d *Docker) ExecWithStdin(ctx context.Context, command string, data []byte, timeout time.Duration) (Result, error) {
	return d.run(ctx, command, data, timeout)
}

func (d *Docker) run(parentCtx context.Context, command string, stdin []byte, timeout time.Duration) (Result, error) {
	if err := parentCtx.Err(); err != nil {
		return Result{}, err
	}
	if timeout <= 0 {
		timeout = defaultTimeout
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if err := parentCtx.Err(); err != nil {
		return Result{}, err
	}

	cmdCtx, cancel := context.WithTimeout(parentCtx, timeout)
	defer cancel()

	// 保留容器内的超时保护，避免宿主服务异常退出后命令无限运行。
	cmd := exec.CommandContext(cmdCtx, "docker", "exec", "-i", "-w", Workspace, d.name,
		"timeout", "-k", "2s", fmt.Sprintf("%.9f", timeout.Seconds()), "bash", "-lc", command)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}

	outW := &limitWriter{max: maxOutput}
	errW := &limitWriter{max: maxOutput}
	cmd.Stdout = outW
	cmd.Stderr = errW

	start := time.Now()
	err := cmd.Run()
	res := Result{Stdout: outW.String(), Stderr: errW.String(), Duration: time.Since(start)}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		res.ExitCode = exitErr.ExitCode()
		res.TimedOut = res.ExitCode == 124 || errors.Is(cmdCtx.Err(), context.DeadlineExceeded) // GNU timeout 超时固定返回 124
		err = nil
	}

	// 取消只会杀掉本机 Docker CLI，持锁重启容器以终止仍在写文件的进程。
	if cmd.Process != nil && (cmdCtx.Err() != nil || res.TimedOut) {
		restartCtx, cancelRestart := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancelRestart()
		_ = exec.CommandContext(restartCtx, "docker", "restart", "-t", "0", d.name).Run()
	}
	if parentCtx.Err() != nil {
		return res, parentCtx.Err()
	}
	return res, err
}

// Close 强制删除容器。
func (d *Docker) Close() error {
	out, err := exec.Command("docker", "rm", "-f", d.name).CombinedOutput()
	if err != nil && !strings.Contains(string(out), "No such container") {
		return fmt.Errorf("删除容器失败: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// IsRunning 检查当前容器是否仍处于运行态。
func (d *Docker) IsRunning(ctx context.Context) bool {
	out, err := exec.CommandContext(ctx, "docker", "inspect", "-f", "{{.State.Running}}", d.name).CombinedOutput()
	return err == nil && strings.TrimSpace(string(out)) == "true"
}

// Quote 把字符串安全地放进 shell 脚本（单引号包裹）。
func Quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func containerName(sessionID string) string {
	return "agent-sbx-" + safeName(sessionID)
}

func workspacePath(baseDir, sessionID string) (string, error) {
	abs, err := filepath.Abs(baseDir)
	if err != nil {
		return "", fmt.Errorf("解析沙箱目录 %q: %w", baseDir, err)
	}
	return filepath.Join(abs, safeName(sessionID)), nil
}

func safeName(s string) string {
	cleaned := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, strings.ToLower(s))
	if cleaned == "" {
		return "default"
	}
	return cleaned
}

// seedDir 写入初始记忆文件；已存在的文件跳过，避免覆盖会话恢复后的内容。
func seedDir(hostWS string, files map[string]string) error {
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

// limitWriter 只保留前 max 字节（超出丢弃并在末尾提示）。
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
	if !w.truncated {
		return w.buf.String()
	}
	return w.buf.String() + "\n... [输出过长已截断]"
}
