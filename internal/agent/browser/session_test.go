package browser

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// 分别统计关闭页面和销毁容器，验证一个标签页退出不会中断其他标签页。
type trackingInstance struct {
	fakeInstance
	drops, removals atomic.Int32
	rejectDrop      bool
}

func (f *trackingInstance) call(ctx context.Context, cmd command) (response, error) {
	if cmd.Op == opDropPage {
		f.drops.Add(1)
		if f.rejectDrop {
			return response{Error: "DROP_FAILED"}, nil
		}
	}
	return f.fakeInstance.call(ctx, cmd)
}

func (f *trackingInstance) remove() error {
	f.removals.Add(1)
	return f.fakeInstance.remove()
}

// openTestTab 打开一个模拟页面，测试结束时自动回收。
func openTestTab(t *testing.T, m *Manager, parent context.Context) *Tab {
	t.Helper()
	tab, err := m.OpenTab(parent, 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tab.Close() })
	if _, err := tab.Do(parent, ActionOpen, "https://docs.example", ""); err != nil {
		t.Fatal(err)
	}
	return tab
}

func TestOpenTabStartsSessionBeforeFirstFrame(t *testing.T) {
	profiles := newFixtureProfileStore()
	m := testManager(t, profiles)
	ctx := t.Context()
	starts := 0
	m.newInstance = func() instance {
		return &fakeInstance{started: func(context.Context) error {
			starts++
			if profiles.loads.Load() != 1 {
				t.Errorf("expected profile before container startup, loads=%d", profiles.loads.Load())
			}
			return nil
		}}
	}
	sidebar, err := m.OpenTab(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer sidebar.Close()
	if !sidebar.Active() || len(m.sessions) != 1 || profiles.loads.Load() != 1 || starts != 1 {
		t.Fatal("OpenTab returned before the session was ready")
	}

	if _, err := sidebar.Manual(ctx, Input{Kind: InputFrame}); err != nil {
		t.Fatal(err)
	}
	agent := openTestTab(t, m, ctx)
	if starts != 1 || profiles.loads.Load() != 1 || profiles.saves.Load() != 1 {
		t.Fatalf("starts=%d loads=%d saves=%d", starts, profiles.loads.Load(), profiles.saves.Load())
	}
	if sidebar.session != agent.session || sidebar.id == agent.id {
		t.Fatal("sidebar and agent should have distinct pages in one session")
	}
}

func TestExplicitSaveAndCloseAlwaysReleases(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fail  commandOp
		saves int32
	}{
		{"disconnect", "", 1},
		{"checkpoint failed", opCheckpoint, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			profiles := newFixtureProfileStore()
			m := testManager(t, profiles)
			f := &trackingInstance{fakeInstance: fakeInstance{failOp: tc.fail}}
			m.newInstance = func() instance { return f }
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			tab, err := m.OpenTab(ctx, 1)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = tab.Manual(ctx, Input{Kind: InputFrame}); err != nil {
				t.Fatal(err)
			}
			cancel()
			_, _ = tab.SaveState(context.Background())
			tab.Close()
			tab.Close()
			if profiles.saves.Load() != tc.saves || f.drops.Load() != 1 || f.removals.Load() != 1 {
				t.Fatalf("saves=%d drops=%d removals=%d", profiles.saves.Load(), f.drops.Load(), f.removals.Load())
			}
		})
	}
}

func TestConcurrentTabsReleaseFailedSession(t *testing.T) {
	m := newManager(nil)
	f := &trackingInstance{}
	m.newInstance = func() instance { return f }
	var starts atomic.Int32
	f.started = func(ctx context.Context) error {
		starts.Add(1)
		// 等两个标签页都拿到引用后再模拟失败，避免测成两次独立启动。
		for {
			m.mu.Lock()
			refs := m.sessions[1].refs
			m.mu.Unlock()
			if refs == 2 {
				return errors.New("startup failed")
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Millisecond):
			}
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			if _, err := m.OpenTab(ctx, 1); err == nil {
				t.Error("expected startup failure")
			}
		})
	}
	wg.Wait()
	if ctx.Err() != nil || starts.Load() != 1 || f.removals.Load() != 1 || len(m.sessions) != 0 {
		t.Fatalf("starts=%d removals=%d sessions=%d ctx=%v", starts.Load(), f.removals.Load(), len(m.sessions), ctx.Err())
	}
	m.Close()
}

func TestClosePageKeepsSiblingAndAllowsReopen(t *testing.T) {
	m := testManager(t, nil)
	f := &trackingInstance{}
	m.newInstance = func() instance { return f }
	ctx := t.Context()
	a, b := openTestTab(t, m, ctx), openTestTab(t, m, ctx)
	oldID := a.id
	if _, err := a.Do(ctx, ActionClose, "", ""); err != nil {
		t.Fatal(err)
	}
	if a.Active() || !b.Active() || f.drops.Load() != 1 || f.removals.Load() != 0 {
		t.Fatal("closing a page must drop only that page")
	}
	a = openTestTab(t, m, ctx)
	if a.id == oldID || a.session != b.session {
		t.Fatal("expected a new page in the same user session")
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	if f.drops.Load() != 3 || f.removals.Load() != 1 {
		t.Fatal("only the last tab should close the user session")
	}
}

func TestDropFailure(t *testing.T) {
	for _, tc := range []struct {
		name     string
		instance *trackingInstance
	}{
		{"communication", &trackingInstance{fakeInstance: fakeInstance{failOp: opDropPage}}},
		{"rejected", &trackingInstance{rejectDrop: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := testManager(t, nil)
			m.newInstance = func() instance { return tc.instance }
			ctx := t.Context()
			a, b := openTestTab(t, m, ctx), openTestTab(t, m, ctx)
			if snapshot, err := a.Do(ctx, ActionClose, "", ""); err == nil || snapshot.Text != "" {
				t.Fatalf("false success on drop failure: %q, %v", snapshot.Text, err)
			}
			if a.Active() || !b.Active() {
				t.Fatal("failed drop must detach only its own tab")
			}
			if err := b.Close(); err == nil {
				t.Fatal("Close ignored drop failure")
			}
			if tc.instance.drops.Load() != 2 || tc.instance.removals.Load() != 1 {
				t.Fatal("failed drops must still release the container exactly once")
			}
		})
	}
}

func TestConcurrentTabClose(t *testing.T) {
	m := testManager(t, nil)
	f := &trackingInstance{}
	m.newInstance = func() instance { return f }
	ctx := t.Context()
	tab := openTestTab(t, m, ctx)
	sibling := openTestTab(t, m, t.Context())
	var wg sync.WaitGroup
	wg.Go(func() { tab.Close() })
	wg.Go(func() { tab.Close() })
	wg.Go(func() { tab.Do(ctx, ActionClose, "", "") })
	wg.Wait()
	if f.drops.Load() != 1 || f.removals.Load() != 0 {
		t.Fatal("concurrent shutdown should drop exactly one page")
	}
	if _, err := sibling.Do(t.Context(), ActionSnapshot, "", ""); err != nil {
		t.Fatal(err)
	}
}

func TestOpenTabFailureKeepsSibling(t *testing.T) {
	m := testManager(t, nil)
	f := &trackingInstance{}
	m.newInstance = func() instance { return f }
	ctx := t.Context()
	sibling := openTestTab(t, m, ctx)
	f.failOp = opNewPage
	if tab, err := m.OpenTab(ctx, 1); err == nil || tab != nil {
		t.Fatal("OpenTab did not report a page creation failure")
	}
	if f.drops.Load() != 1 || f.removals.Load() != 0 || sibling.session.refs != 1 {
		t.Fatal("failure must release only the failed page")
	}
	if _, err := sibling.Do(ctx, ActionSnapshot, "", ""); err != nil {
		t.Fatal(err)
	}
}

func TestTabSurvivesCreatingJob(t *testing.T) {
	m := testManager(t, nil)
	ctx, cancel := context.WithCancel(t.Context())
	tab := openTestTab(t, m, ctx)
	cancel()
	if _, err := tab.Manual(t.Context(), Input{Kind: InputFrame}); err != nil {
		t.Fatal("sidebar lost the page after job cancellation", err)
	}
	m.Close()
	if tab.Active() {
		t.Fatal("shutdown left a tab active")
	}
}

func TestPageCommandRejectsManagementOps(t *testing.T) {
	for _, op := range []commandOp{opStartSession, opRenewSession, opNewPage, opDropPage, opCheckpoint, opManual, opComplete, opRead} {
		if _, err := Action(op).pageCommand("", ""); err == nil {
			t.Fatalf("management command %q forwarded as a page action", op)
		}
	}
}
