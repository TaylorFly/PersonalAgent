package browser

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const browserImage = "swift-browser:v2"

//go:embed seccomp.json
var seccompProfile []byte

// docker 在 ctx 控制下执行 Docker CLI，args 首项为子命令，其余为参数。
// 成功时返回去掉首尾空白的合并输出，失败时将输出附在错误中。
func docker(ctx context.Context, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("docker %s: %w (%s)", args[0], err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// NewManager 会清理 node 上次运行遗留的容器，同一节点只应启动一个管理进程。
func NewManager(ctx context.Context, node string, profiles ProfileStore) (*Manager, error) {
	tag := fmt.Sprintf("%x", sha256.Sum256([]byte(node)))[:12]
	label := fmt.Sprintf("swift.browser=%s-%d", tag, os.Getuid())
	dirPrefix := "/tmp/swift-browser-" + tag + "-slot-"

	// 清理容器，使用docker ps -aq查询，清理残留的文件夹
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	ids, err := docker(ctx, "ps", "-aq", "--filter", "label="+label) // a: all, q: quite, only ID
	if err != nil {
		return nil, err
	}
	if ids != "" {
		args := append([]string{"rm", "-f"}, strings.Fields(ids)...)
		if _, err := docker(ctx, args...); err != nil {
			return nil, err
		}
	}
	dirs, _ := filepath.Glob(dirPrefix + "*")
	for _, dir := range dirs {
		_ = os.RemoveAll(dir)
	}

	m := newManager(profiles)
	m.newInstance = func() instance {
		id := sessionID()
		return &container{
			dir:   dirPrefix + id,
			name:  "swift-browser-" + id,
			label: label,
		}
	}
	return m, nil
}

// container 实现 instance，通过挂载到容器内 /control 的目录与浏览器服务通信。
type container struct {
	name, label string
	dir         string
	client      *http.Client
}

// start 创建通信目录并启动容器，在 ctx 到期前等待浏览器服务创建套接字。
func (d *container) start(ctx context.Context) error {
	if err := os.Mkdir(d.dir, 0700); err != nil {
		return err
	}
	// Docker CLI 需要本地文件路径，放在通信目录中可随容器一起清理。
	seccompPath := filepath.Join(d.dir, "seccomp.json")
	if err := os.WriteFile(seccompPath, seccompProfile, 0600); err != nil {
		return err
	}

	args := []string{
		"run", "-d", "--rm", "--init", "--pull=never",
		"--name=" + d.name, "--network=host",
		"--label=" + d.label,
		fmt.Sprintf("--label=swift.expires=%d", time.Now().Add(26*time.Minute).Unix()),

		// 宿主机的通信目录权限为 0700，容器需要以同一用户创建套接字。
		fmt.Sprintf("--user=%d:%d", os.Getuid(), os.Getgid()),
		"-v", d.dir + ":/control",

		"--read-only", "--tmpfs=/tmp:noexec,nosuid,size=1g",
		"--cap-drop=ALL", "--security-opt=no-new-privileges",
		"--security-opt=seccomp=" + seccompPath,
		"--cpus=2", "--memory=2g", "--memory-swap=2g", "--pids-limit=512",
		browserImage,
	}
	if _, err := docker(ctx, args...); err != nil {
		return err
	}

	// docker run -d 返回时，容器内的浏览器服务可能尚未开始监听。
	path := filepath.Join(d.dir, "browser.sock")
	d.client = &http.Client{
		Transport: &http.Transport{
			DisableKeepAlives: true,
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", path)
			},
		},
	}
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		if _, err := os.Stat(path); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}

// call 将 msg 编码为 JSON，通过当前容器的 Unix 套接字发送请求，ctx 控制请求期限。
// 编解码失败、通信失败或 HTTP 状态非 200 时返回错误。网页操作的错误保留在 response.Error。
func (d *container) call(ctx context.Context, msg command) (response, error) {
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(msg); err != nil {
		return response{}, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", "http://browser/", &buf)
	if err != nil {
		return response{}, err
	}
	res, err := d.client.Do(req)
	if err != nil {
		return response{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return response{}, errors.New("browser command rejected")
	}
	var out response
	err = json.NewDecoder(io.LimitReader(res.Body, MaxStateBytes+(400<<10))).Decode(&out)
	return out, err
}

// remove 删除容器并清理通信目录。容器可能已自动退出，删除失败时需再次确认是否仍存在。
func (d *container) remove() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := docker(ctx, "rm", "-f", d.name); err != nil {
		ids, check := docker(ctx, "ps", "-aq", "--filter", "name=^/"+d.name+"$")
		if check != nil || ids != "" {
			return err
		}
	}
	return os.RemoveAll(d.dir)
}
