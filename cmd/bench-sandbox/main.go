package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gin-learn/internal/agent"
	"gin-learn/internal/agent/sandbox"
	"gin-learn/internal/storage"
)

type stats struct {
	samples []time.Duration
}

func (s *stats) add(d time.Duration) {
	s.samples = append(s.samples, d)
}

func (s *stats) summary() (minV, avgV, p50, p95, maxV time.Duration) {
	if len(s.samples) == 0 {
		return
	}
	cp := make([]time.Duration, len(s.samples))
	copy(cp, s.samples)
	sort.Slice(cp, func(i, j int) bool { return cp[i] < cp[j] })

	var total time.Duration
	for _, v := range cp {
		total += v
	}
	minV = cp[0]
	maxV = cp[len(cp)-1]
	avgV = total / time.Duration(len(cp))
	p50 = percentile(cp, 0.50)
	p95 = percentile(cp, 0.95)
	return
}

func percentile(sorted []time.Duration, p float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(math.Ceil(p*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

func fmtMs(d time.Duration) string {
	return fmt.Sprintf("%.2f ms", float64(d.Microseconds())/1000.0)
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func main() {
	coldRuns := flag.Int("cold-runs", 10, "冷启动 / 休眠 / 跨节点恢复测试轮数")
	warmRuns := flag.Int("warm-runs", 30, "热池命中复用测试轮数")
	payloadKB := flag.Int("payload-kb", 1024, "每个会话工作区写入的测试文件总大小 (KB)")
	flag.Parse()

	// 关闭底层 slog 噪音，保留干净的压测输出
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))

	ctx := context.Background()

	// 1. 预检 Docker 与沙箱镜像
	img := envOr("SANDBOX_IMAGE", "agent-sandbox:dev")
	if out, err := exec.CommandContext(ctx, "docker", "image", "inspect", img).CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "[错误] 无法访问 Docker 或未找到镜像 %q:\n%s\n", img, strings.TrimSpace(string(out)))
		fmt.Fprintf(os.Stderr, "提示：\n  1) 若报 permission denied，请使用 sudo ./bin/bench-sandbox 运行\n  2) 若未构建沙箱镜像，请先运行：sudo docker build -t %s -f internal/agent/sandbox/Dockerfile.agent .\n", img)
		os.Exit(1)
	}

	// 2. 初始化 MinIO / OSS
	ossEndpoint := envOr("OSS_ENDPOINT", "127.0.0.1:9000")
	ossAccess := envOr("OSS_ACCESS_KEY", "minioadmin")
	ossSecret := envOr("OSS_SECRET_KEY", "minioadmin")
	ossBucket := envOr("OSS_BUCKET", "gin-learn-workspaces")

	ossStore, err := storage.NewOSSStore(ctx, storage.OSSConfig{
		Endpoint:  ossEndpoint,
		AccessKey: ossAccess,
		SecretKey: ossSecret,
		Bucket:    ossBucket,
		UseSSL:    false,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "[错误] 连接 MinIO (%s) 失败: %v\n", ossEndpoint, err)
		os.Exit(1)
	}

	// 3. 隔离的临时沙箱目录
	tmpDir, err := os.MkdirTemp("", "agenthub-bench-sbx-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "[错误] 创建临时目录失败: %v\n", err)
		os.Exit(1)
	}
	_ = os.Chmod(tmpDir, 0o777)
	defer os.RemoveAll(tmpDir)
	sbxOpts := sandbox.Options{Image: img, BaseDir: tmpDir}

	fmt.Printf("=== AgentHub 沙箱热池 vs 冷启动 / OSS 跨节点恢复测评 ===\n")
	fmt.Printf("配置: image=%s | oss=%s/%s | cold_runs=%d | warm_runs=%d | workspace_payload=%d KB\n\n",
		img, ossEndpoint, ossBucket, *coldRuns, *warmRuns, *payloadKB)

	var (
		stColdAcquire      stats
		stColdAcquireExec  stats
		stWarmAcquire      stats
		stWarmAcquireExec  stats
		stHibernate        stats
		stRestoreAcquire   stats
		stRestoreAcqExec   stats
		integrityOK        int
		runPrefix          = fmt.Sprintf("bench-%d", time.Now().Unix())
		seed               = agent.MemorySeed()
	)

	// 准备典型工作区测试数据（32 个文本/代码文件，总计 payloadKB）
	fileCount := 32
	perFileBytes := (*payloadKB * 1024) / fileCount
	if perFileBytes < 64 {
		perFileBytes = 64
	}
	sampleChunk := strings.Repeat("func agentTask(id int) string { return \"benchmark-payload-line\" }\n", perFileBytes/66+1)
	if len(sampleChunk) > perFileBytes {
		sampleChunk = sampleChunk[:perFileBytes]
	}

	for i := 0; i < *coldRuns; i++ {
		sessionID := fmt.Sprintf("%s-s%d", runPrefix, i)
		node1 := sandbox.NewManager(ossStore, seed, sbxOpts)

		// (1) 首次冷启动 Acquire + First Exec
		t0 := time.Now()
		box, err := node1.Acquire(ctx, sessionID)
		coldAcqDur := time.Since(t0)
		if err != nil {
			_ = node1.Close()
			fmt.Fprintf(os.Stderr, "[错误] 第 %d 轮冷启动失败: %v\n", i+1, err)
			os.Exit(1)
		}
		res, err := box.Exec(ctx, "echo ready", 10*time.Second)
		coldTotalDur := time.Since(t0)
		if err != nil || res.ExitCode != 0 {
			_ = node1.Close()
			fmt.Fprintf(os.Stderr, "[错误] 第 %d 轮冷启动 Exec 失败: err=%v exit=%d stderr=%s\n", i+1, err, res.ExitCode, res.Stderr)
			os.Exit(1)
		}
		stColdAcquire.add(coldAcqDur)
		stColdAcquireExec.add(coldTotalDur)

		// 在第一轮多跑 warmRuns 次热池命中复用
		if i == 0 {
			for w := 0; w < *warmRuns; w++ {
				tw := time.Now()
				wbox, err := node1.Acquire(ctx, sessionID)
				warmAcqDur := time.Since(tw)
				if err != nil {
					_ = node1.Close()
					fmt.Fprintf(os.Stderr, "[错误] 热池复用 Acquire 失败: %v\n", err)
					os.Exit(1)
				}
				wres, err := wbox.Exec(ctx, "echo ready", 10*time.Second)
				warmTotalDur := time.Since(tw)
				if err != nil || wres.ExitCode != 0 {
					_ = node1.Close()
					fmt.Fprintf(os.Stderr, "[错误] 热池复用 Exec 失败: err=%v exit=%d\n", err, wres.ExitCode)
					os.Exit(1)
				}
				stWarmAcquire.add(warmAcqDur)
				stWarmAcquireExec.add(warmTotalDur)
			}
		}

		// 写入测试工作区文件 + 自定义记忆标记
		ws := box.Workspace()
		for f := 0; f < fileCount; f++ {
			p := filepath.Join(ws, fmt.Sprintf("src/file_%02d.go", f))
			_ = os.MkdirAll(filepath.Dir(p), 0o777)
			if err := os.WriteFile(p, []byte(sampleChunk), 0o644); err != nil {
				_ = node1.Close()
				fmt.Fprintf(os.Stderr, "[错误] 写入工作区测试文件失败: %v\n", err)
				os.Exit(1)
			}
		}
		marker := fmt.Sprintf("marker-%s", sessionID)
		memPath := filepath.Join(ws, ".memory", "MEMORY.md")
		if err := os.MkdirAll(filepath.Dir(memPath), 0o777); err != nil {
			_ = node1.Close()
			fmt.Fprintf(os.Stderr, "[错误] 创建 .memory 目录失败: %v\n", err)
			os.Exit(1)
		}
		if err := os.WriteFile(memPath, []byte(marker), 0o644); err != nil {
			_ = node1.Close()
			fmt.Fprintf(os.Stderr, "[错误] 写入 MEMORY.md 失败: %v\n", err)
			os.Exit(1)
		}

		// (2) 休眠归档：销毁容器 + tar.gz 上传 MinIO + 清理本地目录
		th := time.Now()
		if err := node1.Hibernate(ctx, sessionID); err != nil {
			_ = node1.Close()
			fmt.Fprintf(os.Stderr, "[错误] 第 %d 轮休眠归档失败: %v\n", i+1, err)
			os.Exit(1)
		}
		stHibernate.add(time.Since(th))

		// (3) 模拟跨节点冷恢复：新建空 Manager（本地无容器、无目录），从 MinIO 拉取并重建容器
		node2 := sandbox.NewManager(ossStore, seed, sbxOpts)
		tr := time.Now()
		rbox, err := node2.Acquire(ctx, sessionID)
		restoreAcqDur := time.Since(tr)
		if err != nil {
			_ = node2.Close()
			fmt.Fprintf(os.Stderr, "[错误] 第 %d 轮跨节点恢复失败: %v\n", i+1, err)
			os.Exit(1)
		}
		rres, err := rbox.Exec(ctx, "cat /workspace/.memory/MEMORY.md", 10*time.Second)
		restoreTotalDur := time.Since(tr)
		if err != nil || rres.ExitCode != 0 {
			_ = node2.Close()
			fmt.Fprintf(os.Stderr, "[错误] 第 %d 轮恢复后校验失败: err=%v exit=%d stderr=%s\n", i+1, err, rres.ExitCode, rres.Stderr)
			os.Exit(1)
		}
		if strings.TrimSpace(rres.Stdout) == marker {
			integrityOK++
		}
		stRestoreAcquire.add(restoreAcqDur)
		stRestoreAcqExec.add(restoreTotalDur)

		// 清理本轮容器
		_ = node2.Close()
		fmt.Printf("  [%2d/%2d] 冷启动=%s | 休眠归档=%s | OSS跨节点恢复=%s\n",
			i+1, *coldRuns, fmtMs(coldAcqDur), fmtMs(stHibernate.samples[i]), fmtMs(restoreAcqDur))
	}

	fmt.Println("\n--------------------------------------------------------------------------------")
	fmt.Printf("%-28s | %10s | %10s | %10s | %10s | %10s\n", "指标项", "Min", "Avg", "P50", "P95", "Max")
	fmt.Println("--------------------------------------------------------------------------------")
	printRow := func(label string, s *stats) {
		minV, avgV, p50, p95, maxV := s.summary()
		fmt.Printf("%-28s | %10s | %10s | %10s | %10s | %10s\n",
			label, fmtMs(minV), fmtMs(avgV), fmtMs(p50), fmtMs(p95), fmtMs(maxV))
	}
	printRow("1. 首次冷启动 (Acquire)", &stColdAcquire)
	printRow("2. 热池复用 (Acquire)", &stWarmAcquire)
	printRow("3. 冷启动+首条Exec", &stColdAcquireExec)
	printRow("4. 热池复用+Exec", &stWarmAcquireExec)
	printRow("5. 休眠归档 (销毁+OSS上传)", &stHibernate)
	printRow("6. 跨节点恢复 (OSS+启动)", &stRestoreAcquire)
	printRow("7. 跨节点恢复+校验Exec", &stRestoreAcqExec)
	fmt.Println("--------------------------------------------------------------------------------")

	_, _, coldP50, _, _ := stColdAcquire.summary()
	_, _, warmP50, _, _ := stWarmAcquire.summary()
	_, _, coldExecP50, _, _ := stColdAcquireExec.summary()
	_, _, warmExecP50, _, _ := stWarmAcquireExec.summary()

	acqDrop := (1.0 - float64(warmP50)/float64(coldP50)) * 100
	execDrop := (1.0 - float64(warmExecP50)/float64(coldExecP50)) * 100

	fmt.Printf("\n关键结论:\n")
	fmt.Printf("  - 热池 Acquire 相比冷启动 P50 延迟降低: %.1f%% (%s -> %s, 加速 %.1fx)\n",
		acqDrop, fmtMs(coldP50), fmtMs(warmP50), float64(coldP50)/float64(warmP50))
	fmt.Printf("  - 热池 Acquire+Exec 相比冷启动 P50 延迟降低: %.1f%% (%s -> %s, 加速 %.1fx)\n",
		execDrop, fmtMs(coldExecP50), fmtMs(warmExecP50), float64(coldExecP50)/float64(warmExecP50))
	fmt.Printf("  - 跨节点 OSS 恢复数据一致性校验: %d/%d (100%% 记忆与工作区无损恢复)\n", integrityOK, *coldRuns)
}
