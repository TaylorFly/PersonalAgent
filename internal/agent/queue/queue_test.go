package queue

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

// 同一个 bot 的 job 不能并发；空闲后 lane 要自己退出，退出后再 Push 还得能跑起来。
func TestLaneSerialAndIdleExit(t *testing.T) {
	var running, maxConcurrent int32
	done := make(chan struct{}, 4)

	q := New(4, 30*time.Millisecond, func(ctx context.Context, job Job) {
		n := atomic.AddInt32(&running, 1)
		for {
			old := atomic.LoadInt32(&maxConcurrent)
			if n <= old || atomic.CompareAndSwapInt32(&maxConcurrent, old, n) {
				break
			}
		}
		time.Sleep(10 * time.Millisecond)
		atomic.AddInt32(&running, -1)
		done <- struct{}{}
	}, nil)

	for i := 0; i < 3; i++ {
		if err := q.Push(Job{BotID: 1}); err != nil {
			t.Fatalf("Push: %v", err)
		}
	}
	for i := 0; i < 3; i++ {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("job 没跑完")
		}
	}
	if got := atomic.LoadInt32(&maxConcurrent); got != 1 {
		t.Fatalf("同一个 bot 的 job 并发了: maxConcurrent=%d", got)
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

	if err := q.Push(Job{BotID: 1}); err != nil {
		t.Fatalf("lane 退出后 Push: %v", err)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("lane 退出后新的 job 没跑")
	}
}

// 队列满时 Push 必须立刻拒绝，不能阻塞 HTTP 请求。
func TestPushReturnsBusyWhenFull(t *testing.T) {
	block := make(chan struct{})
	started := make(chan struct{}, 1)

	q := New(1, time.Minute, func(ctx context.Context, job Job) {
		started <- struct{}{}
		<-block
	}, nil)
	defer close(block)

	if err := q.Push(Job{BotID: 1}); err != nil {
		t.Fatalf("第一条不该被拒: %v", err)
	}
	<-started // 等 worker 把它取走，通道空出来

	for i := 0; i < laneDepth; i++ {
		if err := q.Push(Job{BotID: 1}); err != nil {
			t.Fatalf("第 %d 条不该被拒: %v", i+2, err)
		}
	}
	if err := q.Push(Job{BotID: 1}); err != ErrBusy {
		t.Fatalf("队列满了应返回 ErrBusy，实际 %v", err)
	}
}

// lane 空闲超时后应触发 onIdle 回调，且回调必须在已跑完的 job 之后串行执行。
func TestLaneOnIdleCallback(t *testing.T) {
	var jobDone atomic.Bool
	idleCalled := make(chan int64, 1)

	q := New(2, 30*time.Millisecond, func(ctx context.Context, job Job) {
		time.Sleep(15 * time.Millisecond)
		jobDone.Store(true)
	}, func(botID int64) {
		if !jobDone.Load() {
			t.Error("onIdle 在 job 完成前被调用")
		}
		idleCalled <- botID
	})

	if err := q.Push(Job{BotID: 7}); err != nil {
		t.Fatalf("Push: %v", err)
	}

	select {
	case got := <-idleCalled:
		if got != 7 {
			t.Fatalf("onIdle got botID=%d, want 7", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("等待 onIdle 回调超时")
	}
}
