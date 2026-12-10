package queue

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// 同一个 bot 的任务必须严格串行排空；空闲后触发 onIdle 并退出 lane，退出后再 Wake 仍能重新启动。
func TestLaneSerialDrainAndIdleExit(t *testing.T) {
	var running, maxConcurrent, remaining atomic.Int32
	remaining.Store(3)

	done := make(chan struct{}, 4)
	idleCalled := make(chan int64, 2)

	q := New(4, 30*time.Millisecond, func(ctx context.Context, botID int64) bool {
		if remaining.Add(-1) < 0 {
			remaining.Store(0)
			return false
		}
		n := running.Add(1)
		for {
			old := maxConcurrent.Load()
			if n <= old || maxConcurrent.CompareAndSwap(old, n) {
				break
			}
		}
		time.Sleep(10 * time.Millisecond)
		running.Add(-1)
		done <- struct{}{}
		return true
	}, func(botID int64) {
		idleCalled <- botID
	})

	// 连续发多次唤醒信号会被合并，由单条 lane 串行排空全部 3 条任务
	q.Wake(1)
	q.Wake(1)
	q.Wake(1)

	for i := 0; i < 3; i++ {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("任务未在超时前排空")
		}
	}
	if got := maxConcurrent.Load(); got != 1 {
		t.Fatalf("同一个 bot 的任务并发了: maxConcurrent=%d", got)
	}

	select {
	case got := <-idleCalled:
		if got != 1 {
			t.Fatalf("onIdle got botID=%d, want 1", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("等待 onIdle 回调超时")
	}

	deadline := time.Now().Add(time.Second)
	for {
		q.mu.Lock()
		n := len(q.lanes)
		q.mu.Unlock()
		if n == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("lane 空闲后没退出，会一直漏 goroutine")
		}
		time.Sleep(5 * time.Millisecond)
	}

	// lane 退出后再次唤醒仍能正常工作
	remaining.Store(1)
	q.Wake(1)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("lane 退出后重新唤醒没有执行")
	}
}

// 若收到无效唤醒（例如该 bot 已迁移到其他节点或库里无任务），lane 应直接退出且不触发 onIdle。
func TestSpuriousWakeExitsWithoutCallingOnIdle(t *testing.T) {
	var idleCount atomic.Int32
	checked := make(chan struct{}, 1)

	q := New(2, 20*time.Millisecond, func(ctx context.Context, botID int64) bool {
		checked <- struct{}{}
		return false
	}, func(botID int64) {
		idleCount.Add(1)
	})

	q.Wake(99)
	select {
	case <-checked:
	case <-time.After(time.Second):
		t.Fatal("未调用 drain")
	}

	deadline := time.Now().Add(time.Second)
	for {
		q.mu.Lock()
		n := len(q.lanes)
		q.mu.Unlock()
		if n == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("无效唤醒后 lane 未立刻退出")
		}
		time.Sleep(5 * time.Millisecond)
	}

	time.Sleep(40 * time.Millisecond)
	if idleCount.Load() != 0 {
		t.Fatalf("未执行过任务的 lane 不应触发 onIdle，实际触发 %d 次", idleCount.Load())
	}
}

func TestCancelStopsRunningDrain(t *testing.T) {
	started := make(chan struct{}, 1)
	canceled := make(chan struct{}, 1)
	var ran atomic.Bool

	q := New(2, time.Minute, func(ctx context.Context, botID int64) bool {
		if !ran.CompareAndSwap(false, true) {
			return false
		}
		started <- struct{}{}
		<-ctx.Done()
		canceled <- struct{}{}
		return true
	}, nil)

	q.Wake(5)
	<-started
	q.Cancel(5)

	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("Cancel 未中断正在执行的 drain")
	}
}

type fakeWakeCluster struct {
	nodeID  string
	resolve func(ctx context.Context, botID int64) (string, error)

	mu        sync.Mutex
	published []struct {
		nodeID string
		botID  int64
	}
	onWake func(botID int64)
	subCh  chan struct{}
}

func (f *fakeWakeCluster) NodeID() string { return f.nodeID }
func (f *fakeWakeCluster) ResolveNode(ctx context.Context, botID int64) (string, error) {
	return f.resolve(ctx, botID)
}
func (f *fakeWakeCluster) PublishWake(_ context.Context, nodeID string, botID int64) error {
	f.mu.Lock()
	f.published = append(f.published, struct {
		nodeID string
		botID  int64
	}{nodeID: nodeID, botID: botID})
	f.mu.Unlock()
	return nil
}
func (f *fakeWakeCluster) SubscribeWake(_ context.Context, onWake func(botID int64)) {
	f.mu.Lock()
	f.onWake = onWake
	f.mu.Unlock()
	if f.subCh != nil {
		close(f.subCh)
	}
}

func TestDispatcherLocalFastPathRemotePublishAndSubscribe(t *testing.T) {
	cluster := &fakeWakeCluster{
		nodeID: "node-1",
		subCh:  make(chan struct{}),
		resolve: func(ctx context.Context, botID int64) (string, error) {
			if botID == 10 {
				return "node-1", nil
			}
			return "node-2", nil
		},
	}

	d := NewDispatcher(cluster)
	drained := make(chan int64, 4)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	runDone := make(chan error, 1)
	go func() {
		runDone <- d.Run(ctx, 2, time.Minute, func(ctx context.Context, botID int64) bool {
			drained <- botID
			return false
		}, nil)
	}()

	<-cluster.subCh

	// 1. 目标是本机：直接内存唤醒，不经过 Pub/Sub
	if err := d.Wake(context.Background(), 10); err != nil {
		t.Fatalf("local Wake: %v", err)
	}
	select {
	case got := <-drained:
		if got != 10 {
			t.Fatalf("want botID=10, got %d", got)
		}
	case <-time.After(time.Second):
		t.Fatal("本地内存唤醒超时")
	}
	cluster.mu.Lock()
	if len(cluster.published) != 0 {
		t.Fatalf("本机目标不应走 PublishWake，实际发布 %+v", cluster.published)
	}
	cluster.mu.Unlock()

	// 2. 目标是远端节点：通过 PublishWake 发送
	if err := d.Wake(context.Background(), 20); err != nil {
		t.Fatalf("remote Wake: %v", err)
	}
	cluster.mu.Lock()
	if len(cluster.published) != 1 || cluster.published[0].nodeID != "node-2" || cluster.published[0].botID != 20 {
		t.Fatalf("远端唤醒参数不符: %+v", cluster.published)
	}
	onWake := cluster.onWake
	cluster.mu.Unlock()

	// 3. 收到外部节点发来的唤醒订阅回调 -> 触发本地 lane
	onWake(30)
	select {
	case got := <-drained:
		if got != 30 {
			t.Fatalf("want botID=30, got %d", got)
		}
	case <-time.After(time.Second):
		t.Fatal("订阅回调未唤醒本地 lane")
	}

	cancel()
	if err := <-runDone; err != nil {
		t.Fatalf("Run 退出报错: %v", err)
	}
}
