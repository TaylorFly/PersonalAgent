package browser

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func memoryUsage() int {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return -1
	}
	defer f.Close()
	var total, available int64
	scan := bufio.NewScanner(f)
	for scan.Scan() {
		line := strings.Fields(scan.Text())
		if len(line) < 2 {
			continue
		}
		switch line[0] {
		case "MemTotal:":
			total, _ = strconv.ParseInt(line[1], 10, 64)
		case "MemAvailable:":
			available, _ = strconv.ParseInt(line[1], 10, 64)
		}
	}
	if scan.Err() != nil || total == 0 || available == 0 {
		return -1
	}
	return int((total - available) * 100 / total)
}

func docker(ctx context.Context, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("docker %s: %w (%s)", args[0], err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

func NewManager(ctx context.Context, cfg Config, node string) (*Manager, error) {
	if cfg.Limit <= 0 || cfg.Image == "" || cfg.Idle < 0 || cfg.Idle > time.Minute {
		return nil, errors.New("浏览器需要设置镜像、正数容量和 0~60s 保温时间")
	}
	if os.Getuid() == 0 {
		return nil, errors.New("请使用非 root 用户运行浏览器管理器")
	}
	m := newManager(cfg)
	tag := fmt.Sprintf("%x", sha256.Sum256([]byte(node)))[:12]
	label := "gin-learn.browser=" + tag + "-" + strconv.Itoa(os.Getuid())
	base := filepath.Join("/tmp", "gin-browser-"+strconv.Itoa(os.Getuid())+"-"+tag)
	if err := os.Mkdir(base, 0700); err != nil && !os.IsExist(err) {
		return nil, err
	}
	info, err := os.Lstat(base)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 || int(info.Sys().(*syscall.Stat_t).Uid) != os.Getuid() {
		return nil, errors.New("不安全的浏览器运行目录")
	}
	lock, err := lockNode(filepath.Join(base, "node.lock"))
	if err != nil {
		return nil, err
	}
	m.lock = lock
	initCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	ids, err := docker(initCtx, "ps", "-aq", "--filter", "label="+label)
	if err == nil && ids != "" {
		_, err = docker(initCtx, append([]string{"rm", "-f"}, strings.Fields(ids)...)...)
	}
	if err != nil {
		lock.Close()
		return nil, err
	}
	dirs, _ := filepath.Glob(filepath.Join(base, "slot-*"))
	for _, dir := range dirs {
		_ = os.RemoveAll(dir)
	}
	m.create = func() instance {
		id := sessionID()
		return &container{
			dir:   filepath.Join(base, "slot-"+id),
			cfg:   cfg,
			name:  "gin-browser-" + id,
			label: label,
		}
	}
	m.maintain(memoryUsage())
	go m.sweep()
	return m, nil
}

type container struct {
	name, label string
	dir         string
	cfg         Config
	client      *http.Client
}

func (d *container) start(ctx context.Context) error {
	if err := os.Mkdir(d.dir, 0700); err != nil {
		return err
	}
	if _, err := docker(ctx, d.runArgs()...); err != nil {
		return err
	}
	return d.waitReady(ctx)
}

func (d *container) runArgs() []string {
	args := []string{"run", "--pull=never", "--rm", "--init", "-d", "--name", d.name, "--label", d.label,
		"--label", fmt.Sprintf("gin-learn.expires=%d", time.Now().Add(26*time.Minute).Unix()),
		"--network", "host", "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"--tmpfs", "/tmp:rw,noexec,nosuid,size=1g", "--shm-size", "1g", "--memory", "2g", "--memory-swap", "2g", "--cpus", "2", "--pids-limit", "512",
		"--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()), "-v", d.dir + ":/control:rw"}
	if d.cfg.Seccomp != "" {
		args = append(args, "--security-opt", "seccomp="+d.cfg.Seccomp)
	}
	return append(args,
		"--env", "BROWSER_LOCALE="+d.cfg.Locale,
		"--env", "BROWSER_TIMEZONE="+d.cfg.Timezone,
		d.cfg.Image)
}

func (d *container) waitReady(ctx context.Context) error {
	path := filepath.Join(d.dir, "browser.sock")
	d.client = &http.Client{Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", path)
	}}}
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
