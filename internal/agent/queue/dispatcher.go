package queue

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// WakeCluster 负责解析 bot 归属节点以及跨节点轻量唤醒（基于 Redis Pub/Sub）。
type WakeCluster interface {
	NodeID() string
	ResolveNode(ctx context.Context, botID int64) (string, error)
	PublishWake(ctx context.Context, nodeID string, botID int64) error
	SubscribeWake(ctx context.Context, onWake func(botID int64))
}

// Dispatcher 连接集群唤醒频道与本地串行车道（Queue）：
//   - 目标节点为本机时直接内存唤醒；
//   - 目标节点为远端节点时通过 Redis Pub/Sub 唤醒；
//   - 真正任务持久化在 MySQL bot_jobs，唤醒信号丢失由兜底扫库恢复。
type Dispatcher struct {
	cluster WakeCluster

	mu       sync.RWMutex
	executor *Queue
}

func NewDispatcher(cluster WakeCluster) *Dispatcher {
	return &Dispatcher{cluster: cluster}
}

// Wake 解析 bot 当前归属节点并发送轻量唤醒信号。
func (d *Dispatcher) Wake(ctx context.Context, botID int64) error {
	targetNode, err := d.cluster.ResolveNode(ctx, botID)
	if err != nil {
		return fmt.Errorf("解析唤醒目标节点失败: %w", err)
	}

	if targetNode == d.cluster.NodeID() {
		d.mu.RLock()
		executor := d.executor
		d.mu.RUnlock()
		if executor != nil {
			executor.Wake(botID)
			slog.Debug("本地内存直接唤醒 bot 车道", "botID", botID, "nodeID", targetNode)
			return nil
		}
	}

	if err := d.cluster.PublishWake(ctx, targetNode, botID); err != nil {
		return fmt.Errorf("发布唤醒信号失败: %w", err)
	}
	slog.Debug("已通过集群频道发送唤醒信号", "botID", botID, "targetNode", targetNode)
	return nil
}

// Run 初始化本地串行车道并订阅本节点专属唤醒频道，直到 ctx 取消。
func (d *Dispatcher) Run(ctx context.Context, concurrency int, idleTimeout time.Duration, drain func(context.Context, int64) bool, onIdle func(botID int64)) error {
	executor := New(concurrency, idleTimeout, drain, onIdle)

	d.mu.Lock()
	d.executor = executor
	d.mu.Unlock()

	d.cluster.SubscribeWake(ctx, executor.Wake)
	slog.Info("节点唤醒调度器已启动", "nodeID", d.cluster.NodeID(), "concurrency", concurrency, "idleTimeout", idleTimeout)

	<-ctx.Done()
	slog.Info("节点唤醒调度器已停止", "nodeID", d.cluster.NodeID(), "err", ctx.Err())
	return nil
}

// Cancel 中断本节点上正在执行的指定 bot 任务。
func (d *Dispatcher) Cancel(botID int64) {
	d.mu.RLock()
	executor := d.executor
	d.mu.RUnlock()
	if executor != nil {
		executor.Cancel(botID)
	} else {
		slog.Debug("唤醒调度器尚未启动，跳过取消请求", "botID", botID)
	}
}
