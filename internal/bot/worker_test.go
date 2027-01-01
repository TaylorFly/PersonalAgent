package bot

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"swift/internal/agent/core"
	"swift/internal/agent/queue"
	botbrowser "swift/internal/bot/browser"

	"github.com/openai/openai-go/v3"
)

func TestIsBrowserToolEvent(t *testing.T) {
	call := core.ChatEvent{Type: core.EventToolCall}
	call.ToolCall.Function.Name = "browser_open"
	ordinary := core.ChatEvent{Type: core.EventToolCall}
	ordinary.ToolCall.Function.Name = "read_file"

	for _, tc := range []struct {
		event core.ChatEvent
		want  bool
	}{
		{call, true},
		{ordinary, false},
		{core.ChatEvent{Type: core.EventToolResult, ToolName: "browser_snapshot"}, true},
		{core.ChatEvent{Type: core.EventToolResult, ToolName: "read_file"}, false},
		{core.ChatEvent{Type: core.EventAnswer, ToolName: "browser_open"}, false},
		{core.ChatEvent{Type: core.EventError, ToolName: "browser_open"}, false},
	} {
		if got := botbrowser.IsToolEvent(tc.event); got != tc.want {
			t.Errorf("%s (%q, %q): got %t, want %t", tc.event.Type, tc.event.ToolCall.Function.Name, tc.event.ToolName, got, tc.want)
		}
	}
}

type fakeWorkerStore struct {
	claimFn       func(ctx context.Context, botID int64, nodeID string, leaseTTL time.Duration, maxAttempts int) (*BotJob, error)
	renewFn       func(ctx context.Context, jobID int64, nodeID string, epoch int64, leaseUntil time.Time) (bool, error)
	finishFn      func(ctx context.Context, jobID int64, nodeID string, epoch int64, status string) (bool, error)
	listActFn     func(ctx context.Context, now, stalePendingBefore time.Time, limit int) ([]int64, error)
	appendHistFn  func(ctx context.Context, jobID int64, nodeID string, epoch int64, chatHistory *ChatHistory) (bool, error)
	saveSummaryFn func(ctx context.Context, jobID int64, nodeID string, epoch int64, botID int64, summary string, firstKeptID int64, tokensBefore int) error
}

func (f *fakeWorkerStore) GetBot(context.Context, int64) (*Bot, error) { return &Bot{}, nil }
func (f *fakeWorkerStore) GetContext(context.Context, int64) (*BotContext, error) {
	return &BotContext{}, nil
}
func (f *fakeWorkerStore) SaveSummaryForJob(ctx context.Context, jobID int64, nodeID string, epoch int64, botID int64, summary string, firstKeptID int64, tokensBefore int) error {
	if f.saveSummaryFn != nil {
		return f.saveSummaryFn(ctx, jobID, nodeID, epoch, botID, summary, firstKeptID, tokensBefore)
	}
	return nil
}
func (f *fakeWorkerStore) ListHistoryFrom(context.Context, int64, int64) ([]ChatHistory, error) {
	return nil, nil
}
func (f *fakeWorkerStore) AppendHistoryForJob(ctx context.Context, jobID int64, nodeID string, epoch int64, chatHistory *ChatHistory) (bool, error) {
	if f.appendHistFn != nil {
		return f.appendHistFn(ctx, jobID, nodeID, epoch, chatHistory)
	}
	return true, nil
}
func (f *fakeWorkerStore) ListHistory(context.Context, int64, int) ([]ChatHistory, error) {
	return nil, nil
}
func (f *fakeWorkerStore) ClaimNextJob(ctx context.Context, botID int64, nodeID string, leaseTTL time.Duration, maxAttempts int) (*BotJob, error) {
	if f.claimFn != nil {
		return f.claimFn(ctx, botID, nodeID, leaseTTL, maxAttempts)
	}
	return nil, nil
}
func (f *fakeWorkerStore) RenewJobLease(ctx context.Context, jobID int64, nodeID string, epoch int64, leaseUntil time.Time) (bool, error) {
	if f.renewFn != nil {
		return f.renewFn(ctx, jobID, nodeID, epoch, leaseUntil)
	}
	return true, nil
}
func (f *fakeWorkerStore) FinishJob(ctx context.Context, jobID int64, nodeID string, epoch int64, status string) (bool, error) {
	if f.finishFn != nil {
		return f.finishFn(ctx, jobID, nodeID, epoch, status)
	}
	return true, nil
}
func (f *fakeWorkerStore) ListActionableBotIDs(ctx context.Context, now, stalePendingBefore time.Time, limit int) ([]int64, error) {
	if f.listActFn != nil {
		return f.listActFn(ctx, now, stalePendingBefore, limit)
	}
	return nil, nil
}

type fakeCoord struct {
	nodeID  string
	resolve func(ctx context.Context, botID int64) (string, error)
}

func (c *fakeCoord) NodeID() string { return c.nodeID }
func (c *fakeCoord) ResolveNode(ctx context.Context, botID int64) (string, error) {
	return c.resolve(ctx, botID)
}
func (c *fakeCoord) ReleaseBot(context.Context, int64) error { return nil }

type fakeWorkerQueue struct {
	mu    sync.Mutex
	woken []int64
	err   error
}

func (q *fakeWorkerQueue) Wake(_ context.Context, botID int64) error {
	q.mu.Lock()
	q.woken = append(q.woken, botID)
	q.mu.Unlock()
	return q.err
}
func (q *fakeWorkerQueue) Run(context.Context, int, time.Duration, func(context.Context, int64) bool, func(int64)) error {
	return nil
}

func TestDrainNextJobSkipsWhenOwnedByOtherNode(t *testing.T) {
	claimed := false
	w := &Worker{
		repo: &fakeWorkerStore{
			claimFn: func(ctx context.Context, botID int64, nodeID string, leaseTTL time.Duration, maxAttempts int) (*BotJob, error) {
				claimed = true
				return nil, nil
			},
		},
		coord: &fakeCoord{
			nodeID: "node-1",
			resolve: func(ctx context.Context, botID int64) (string, error) {
				return "node-2", nil
			},
		},
	}

	if got := w.DrainNextJob(context.Background(), 10); got {
		t.Fatal("非本节点归属的 bot 应返回 false")
	}
	if claimed {
		t.Fatal("归属变更后不应尝试抢占数据库任务")
	}
}

func TestDrainNextJobClaimsExecutesAndFinishesWithEpoch(t *testing.T) {
	var (
		finishedID     int64
		finishedNode   string
		finishedEpoch  int64
		finishedStatus string
	)
	w := &Worker{
		repo: &fakeWorkerStore{
			claimFn: func(ctx context.Context, botID int64, nodeID string, leaseTTL time.Duration, maxAttempts int) (*BotJob, error) {
				return &BotJob{ID: 88, BotID: botID, OwnerNode: nodeID, Epoch: 2, Status: JobStatusRunning}, nil
			},
			finishFn: func(ctx context.Context, jobID int64, nodeID string, epoch int64, status string) (bool, error) {
				finishedID = jobID
				finishedNode = nodeID
				finishedEpoch = epoch
				finishedStatus = status
				return true, nil
			},
		},
		coord: &fakeCoord{
			nodeID: "node-1",
			resolve: func(ctx context.Context, botID int64) (string, error) {
				return "node-1", nil
			},
		},
		leaseTTL:           200 * time.Millisecond,
		leaseRenewInterval: 50 * time.Millisecond,
		leaseSafetyMargin:  20 * time.Millisecond,
		runJobFn: func(ctx context.Context, job *BotJob) error {
			return nil
		},
	}

	if got := w.DrainNextJob(context.Background(), 10); !got {
		t.Fatal("成功抢占并执行任务后应返回 true")
	}
	if finishedID != 88 || finishedNode != "node-1" || finishedEpoch != 2 || finishedStatus != JobStatusDone {
		t.Fatalf("FinishJob 参数不符: id=%d node=%q epoch=%d status=%q", finishedID, finishedNode, finishedEpoch, finishedStatus)
	}
}

func TestExecuteJobCancelsAndSkipsFinishOnLeaseLoss(t *testing.T) {
	var finishCalled atomic.Bool
	var runCanceled atomic.Bool

	w := &Worker{
		repo: &fakeWorkerStore{
			renewFn: func(ctx context.Context, jobID int64, nodeID string, epoch int64, leaseUntil time.Time) (bool, error) {
				// 模拟租约被其他节点接管（epoch 已变更）
				return false, nil
			},
			finishFn: func(ctx context.Context, jobID int64, nodeID string, epoch int64, status string) (bool, error) {
				finishCalled.Store(true)
				return true, nil
			},
		},
		coord: &fakeCoord{
			nodeID: "node-1",
			resolve: func(ctx context.Context, botID int64) (string, error) {
				return "node-1", nil
			},
		},
		leaseTTL:           100 * time.Millisecond,
		leaseRenewInterval: 10 * time.Millisecond,
		leaseSafetyMargin:  20 * time.Millisecond,
		runJobFn: func(ctx context.Context, job *BotJob) error {
			select {
			case <-ctx.Done():
				runCanceled.Store(true)
				return ctx.Err()
			case <-time.After(time.Second):
				return nil
			}
		},
	}

	w.executeJob(context.Background(), &BotJob{ID: 99, BotID: 10, Epoch: 1, Status: JobStatusRunning})

	if !runCanceled.Load() {
		t.Fatal("租约丢失后应主动取消正在执行的任务")
	}
	if finishCalled.Load() {
		t.Fatal("租约丢失后不应回写终态，避免覆盖新节点状态")
	}
}

func TestExecuteJobMarksCanceledOnUserStop(t *testing.T) {
	var gotStatus string
	parentCtx, cancel := context.WithCancel(context.Background())

	w := &Worker{
		repo: &fakeWorkerStore{
			finishFn: func(ctx context.Context, jobID int64, nodeID string, epoch int64, status string) (bool, error) {
				gotStatus = status
				return true, nil
			},
		},
		coord: &fakeCoord{nodeID: "node-1"},
		runJobFn: func(ctx context.Context, job *BotJob) error {
			cancel()
			<-ctx.Done()
			return ctx.Err()
		},
	}

	w.executeJob(parentCtx, &BotJob{ID: 100, BotID: 10, Epoch: 1, Status: JobStatusRunning})
	if gotStatus != JobStatusCanceled {
		t.Fatalf("用户取消应写入 canceled 状态，实际 %q", gotStatus)
	}
}

func TestFallbackScannerWakesActionableBots(t *testing.T) {
	mq := &fakeWorkerQueue{}
	w := &Worker{
		repo: &fakeWorkerStore{
			listActFn: func(ctx context.Context, now, stalePendingBefore time.Time, limit int) ([]int64, error) {
				return []int64{10, 20}, nil
			},
		},
		queue: mq,
		coord: &fakeCoord{nodeID: "node-1"},
	}

	w.scanActionableJobs(context.Background())

	if len(mq.woken) != 2 || mq.woken[0] != 10 || mq.woken[1] != 20 {
		t.Fatalf("期望兜底唤醒 [10 20]，实际 %v", mq.woken)
	}
}

type fakeServiceStore struct {
	createErr    error
	created      int
	nextHistID   int64
	history      []ChatHistory
	historySince func(ctx context.Context, botID, afterID int64) ([]ChatHistory, error)
}

func (f *fakeServiceStore) CreateBot(context.Context, *Bot) error           { return nil }
func (f *fakeServiceStore) ListBots(context.Context, int64) ([]*Bot, error) { return nil, nil }
func (f *fakeServiceStore) RemoveBot(context.Context, int64, int64) error   { return nil }
func (f *fakeServiceStore) ListHistory(context.Context, int64, int) ([]ChatHistory, error) {
	return append([]ChatHistory(nil), f.history...), nil
}
func (f *fakeServiceStore) ListHistorySince(ctx context.Context, botID, afterID int64) ([]ChatHistory, error) {
	if f.historySince != nil {
		return f.historySince(ctx, botID, afterID)
	}
	var out []ChatHistory
	for _, row := range f.history {
		if row.BotID == botID && row.ID > afterID {
			out = append(out, row)
		}
	}
	return out, nil
}
func (f *fakeServiceStore) CreateUserMessageAndJob(_ context.Context, h *ChatHistory, _ *BotJob, _ int) error {
	if f.createErr != nil {
		return f.createErr
	}
	f.created++
	f.nextHistID++
	if h != nil {
		h.ID = f.nextHistID
	}
	return nil
}

func TestSendMessagePersistsEvenIfWakeFailsAndPropagatesBusy(t *testing.T) {
	store := &fakeServiceStore{}
	waker := &fakeWorkerQueue{err: errors.New("redis pubsub down")}
	sv := NewBotService(store, waker, nil)

	id, err := sv.SendMessage(context.Background(), 1, 7, "hello")
	if err != nil {
		t.Fatalf("任务落库后即使唤醒失败也不应报错，实际: %v", err)
	}
	if id != 1 {
		t.Fatalf("期望返回落库 historyID=1，实际 %d", id)
	}
	if store.created != 1 {
		t.Fatalf("期望落库 1 条任务，实际 %d", store.created)
	}

	storeBusy := &fakeServiceStore{createErr: queue.ErrBusy}
	svBusy := NewBotService(storeBusy, &fakeWorkerQueue{}, nil)
	if _, err := svBusy.SendMessage(context.Background(), 1, 7, "hello"); !errors.Is(err, queue.ErrBusy) {
		t.Fatalf("待执行任务满时应返回 queue.ErrBusy，实际: %v", err)
	}
}

func TestHistorySincePopulatesIDAndPreservesLeadingToolResult(t *testing.T) {
	store := &fakeServiceStore{
		history: []ChatHistory{
			{ID: 10, BotID: 7, Role: RoleUser, Source: SourceUser, Content: "q"},
			{ID: 11, BotID: 7, Role: RoleTool, Source: SourceUser, Content: "tool out"},
			{ID: 12, BotID: 7, Role: RoleAssistant, Source: SourceUser, Content: "done"},
		},
	}
	sv := NewBotService(store, &fakeWorkerQueue{}, nil)

	vos, err := sv.HistorySince(context.Background(), 7, 10)
	if err != nil {
		t.Fatalf("HistorySince failed: %v", err)
	}
	if len(vos) != 2 || vos[0].ID != 11 || vos[0].Type != core.EventToolResult || vos[1].ID != 12 || vos[1].Type != core.EventAnswer {
		t.Fatalf("HistorySince 应保留紧随游标后的 tool_result 并填充 ID，实际: %+v", vos)
	}
}

func TestPublishDropsSSEAndTriggersLeaseLostOnFencingReject(t *testing.T) {
	bus := core.NewEventBus(nil)
	ch, unsub, err := bus.Subscribe(context.Background(), 42)
	if err != nil {
		t.Fatalf("Subscribe failed: %v", err)
	}
	defer unsub()

	var (
		gotJobID int64
		gotNode  string
		gotEpoch int64
		lost     atomic.Bool
	)
	w := &Worker{
		bus:   bus,
		coord: &fakeCoord{nodeID: "node-old"},
		repo: &fakeWorkerStore{
			appendHistFn: func(ctx context.Context, jobID int64, nodeID string, epoch int64, h *ChatHistory) (bool, error) {
				gotJobID = jobID
				gotNode = nodeID
				gotEpoch = epoch
				return false, ErrJobLeaseLost
			},
		},
	}

	job := &BotJob{ID: 77, BotID: 42, Epoch: 1, Source: SourceUser}
	w.publish(context.Background(), job, core.NewAnswer("stale answer", 42), &lost, func() {
		lost.Store(true)
	})

	if gotJobID != 77 || gotNode != "node-old" || gotEpoch != 1 {
		t.Fatalf("Fencing 参数传递错误: jobID=%d node=%q epoch=%d", gotJobID, gotNode, gotEpoch)
	}
	if !lost.Load() {
		t.Fatal("写库遇到 ErrJobLeaseLost 应立即触发 onLeaseLost")
	}
	select {
	case ev := <-ch:
		t.Fatalf("租约失效后不应向 SSE 推送事件，却收到: %+v", ev)
	default:
	}
}

func TestPublishSkipsWriteAndSSEWhenLeaseAlreadyLost(t *testing.T) {
	bus := core.NewEventBus(nil)
	ch, unsub, err := bus.Subscribe(context.Background(), 42)
	if err != nil {
		t.Fatalf("Subscribe failed: %v", err)
	}
	defer unsub()

	var dbCalled atomic.Bool
	w := &Worker{
		bus:   bus,
		coord: &fakeCoord{nodeID: "node-old"},
		repo: &fakeWorkerStore{
			appendHistFn: func(ctx context.Context, jobID int64, nodeID string, epoch int64, h *ChatHistory) (bool, error) {
				dbCalled.Store(true)
				return true, nil
			},
		},
	}

	var lost atomic.Bool
	lost.Store(true)
	job := &BotJob{ID: 77, BotID: 42, Epoch: 1, Source: SourceUser}

	w.publish(context.Background(), job, core.NewAnswer("stale", 42), &lost, nil)
	w.publish(context.Background(), job, core.NewError(errors.New("已停止"), 42), &lost, nil)

	if dbCalled.Load() {
		t.Fatal("租约已标记失效时不应再尝试写库")
	}
	select {
	case ev := <-ch:
		t.Fatalf("租约已标记失效时不应再推送 SSE（含 Error 事件），却收到: %+v", ev)
	default:
	}
}

func TestPublishPersistsWithFencingThenEmitsSSE(t *testing.T) {
	bus := core.NewEventBus(nil)
	ch, unsub, err := bus.Subscribe(context.Background(), 42)
	if err != nil {
		t.Fatalf("Subscribe failed: %v", err)
	}
	defer unsub()

	var persisted *ChatHistory
	w := &Worker{
		bus:   bus,
		coord: &fakeCoord{nodeID: "node-new"},
		repo: &fakeWorkerStore{
			appendHistFn: func(ctx context.Context, jobID int64, nodeID string, epoch int64, h *ChatHistory) (bool, error) {
				h.ID = 321
				cp := *h
				cp.JobID = jobID
				cp.JobEpoch = epoch
				persisted = &cp
				return true, nil
			},
		},
	}

	var lost atomic.Bool
	job := &BotJob{ID: 88, BotID: 42, Epoch: 2, Source: SourceUser}
	w.publish(context.Background(), job, core.NewAnswer("fresh answer", 42), &lost, func() {
		lost.Store(true)
	})

	if lost.Load() {
		t.Fatal("正常写入不应触发 leaseLost")
	}
	if persisted == nil || persisted.ID != 321 || persisted.JobID != 88 || persisted.JobEpoch != 2 || persisted.Content != "fresh answer" {
		t.Fatalf("持久化结果不符合预期: %+v", persisted)
	}
	select {
	case ev := <-ch:
		if ev.ID != 321 || ev.Type != core.EventAnswer || ev.Payload != "fresh answer" {
			t.Fatalf("SSE 事件不符合预期: %+v", ev)
		}
	default:
		t.Fatal("写库成功后应推送 SSE 事件")
	}
}

func TestHistoryStoreSaveTriggersLeaseLostOnFencingReject(t *testing.T) {
	var (
		gotJobID int64
		gotNode  string
		gotEpoch int64
		lost     atomic.Bool
	)
	store := historyStore{
		repo: &fakeWorkerStore{
			saveSummaryFn: func(ctx context.Context, jobID int64, nodeID string, epoch int64, botID int64, summary string, firstKeptID int64, tokensBefore int) error {
				gotJobID = jobID
				gotNode = nodeID
				gotEpoch = epoch
				return ErrJobLeaseLost
			},
		},
		botID:  42,
		jobID:  91,
		nodeID: "node-old",
		epoch:  1,
		onLeaseLost: func() {
			lost.Store(true)
		},
	}

	err := store.Save(context.Background(), "sum", 10, 1000)
	if !errors.Is(err, ErrJobLeaseLost) {
		t.Fatalf("期望返回 ErrJobLeaseLost，实际: %v", err)
	}
	if gotJobID != 91 || gotNode != "node-old" || gotEpoch != 1 {
		t.Fatalf("SaveSummaryForJob 参数不符: jobID=%d node=%q epoch=%d", gotJobID, gotNode, gotEpoch)
	}
	if !lost.Load() {
		t.Fatal("摘要保存遇到 ErrJobLeaseLost 应触发 onLeaseLost")
	}
}

func TestBrowserFlagMatchesLiveAndHistory(t *testing.T) {
	bus := core.NewEventBus(nil)
	ch, unsub, err := bus.Subscribe(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	defer unsub()
	var row ChatHistory
	w := Worker{bus: bus, coord: &fakeCoord{nodeID: "node"}, repo: &fakeWorkerStore{
		appendHistFn: func(_ context.Context, _ int64, _ string, _ int64, h *ChatHistory) (bool, error) {
			row = *h
			return true, nil
		},
	}}
	call := core.ChatEvent{Type: core.EventToolCall, BotID: 1}
	call.ToolCall.Function.Name = "browser_open"
	answer := core.NewAnswer("网页标题", 1)
	answer.Browser = true
	for _, event := range []core.ChatEvent{
		botbrowser.RedactEvent(call),
		botbrowser.RedactEvent(core.NewToolResult("browser_open", openai.ToolMessage("网页来源 https://example.com", "a"), 1)),
		core.NewToolResult("read_file", openai.ToolMessage("网页来源 https://example.com", "b"), 1),
		answer,
	} {
		w.publish(t.Context(), &BotJob{ID: 1, BotID: 1}, event, nil, nil)
		history, err := rowToVO(row)
		if err != nil {
			t.Fatal(err)
		}
		select {
		case live := <-ch:
			if live.Browser != event.Browser || history.Browser != event.Browser || history.Type != live.Type {
				t.Fatalf("browser=%t live=%+v history=%+v", event.Browser, live, history)
			}
		default:
			t.Fatal("missing live event")
		}
	}
}
