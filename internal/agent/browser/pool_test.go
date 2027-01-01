package browser

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

type fakeInstance struct {
	failOp  commandOp
	started func(context.Context) error
	removed func() error
	state   json.RawMessage
}

func (f *fakeInstance) start(ctx context.Context) error {
	if f.started != nil {
		return f.started(ctx)
	}
	return nil
}

func (f *fakeInstance) remove() error {
	if f.removed != nil {
		return f.removed()
	}
	return nil
}

func (f *fakeInstance) call(_ context.Context, cmd command) (response, error) {
	if cmd.Op == f.failOp {
		return response{}, errors.New("connection lost")
	}
	if cmd.Op == opCheckpoint {
		state := f.state
		if state == nil {
			state = json.RawMessage(`{"cookies":[],"origins":[]}`)
		}
		return response{State: state}, nil
	}
	return response{Text: "ok", Image: []byte("jpg")}, nil
}

func testManager(t *testing.T, profiles ProfileStore) *Manager {
	m := newManager(profiles)
	m.newInstance = func() instance { return &fakeInstance{} }
	t.Cleanup(m.Close)
	return m
}

func TestLastTabRemovesContainer(t *testing.T) {
	m := testManager(t, nil)
	var removed atomic.Int32
	m.newInstance = func() instance {
		return &fakeInstance{removed: func() error {
			removed.Add(1)
			return nil
		}}
	}
	ctx := t.Context()
	first := openTestTab(t, m, ctx)
	sibling := openTestTab(t, m, ctx)
	original := first.session
	if sibling.session != original || sibling.id == first.id {
		t.Fatal("expected distinct tabs in the same session")
	}
	first.Close()
	if removed.Load() != 0 {
		t.Fatal("removed container while another tab was open")
	}
	snap, err := sibling.Do(ctx, ActionSnapshot, "", "")
	if err != nil || len(snap.PreviewImage) == 0 {
		t.Fatalf("unexpected snapshot: %+v, %v", snap, err)
	}
	sibling.Close()
	if removed.Load() != 1 || len(m.sessions) != 0 {
		t.Fatal("last tab did not immediately release the container")
	}
	next := openTestTab(t, m, ctx)
	if next.session == original || next.session.container == original.container {
		t.Fatal("reopened a released container")
	}
}

func TestNewSessionDuringRemoval(t *testing.T) {
	m := testManager(t, nil)
	removing, unblock := make(chan struct{}), make(chan struct{})
	m.newInstance = func() instance {
		return &fakeInstance{removed: func() error {
			close(removing)
			<-unblock
			return nil
		}}
	}
	first := openTestTab(t, m, t.Context())
	original := first.session
	go first.Close()
	<-removing
	defer close(unblock)

	// Docker 删除旧容器可能很慢，重新打开时不应等待或加入正在退出的会话。
	m.newInstance = func() instance { return &fakeInstance{} }
	next := openTestTab(t, m, t.Context())
	if next.session == original {
		t.Fatal("joined a session being removed")
	}
}

func TestCancelDuringStartup(t *testing.T) {
	m := testManager(t, nil)
	started := make(chan struct{})
	m.newInstance = func() instance {
		return &fakeInstance{started: func(ctx context.Context) error { close(started); <-ctx.Done(); return ctx.Err() }}
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { _, err := m.OpenTab(ctx, 2); done <- err }()
	<-started
	cancel()
	if err := <-done; err == nil {
		t.Fatal("expected cancellation")
	}
	if len(m.sessions) != 0 {
		t.Fatal("startup cancellation left a session behind")
	}
}

func TestSiblingSurvivesFirstCallerCancelDuringStartup(t *testing.T) {
	m := testManager(t, nil)
	started, unblock := make(chan struct{}), make(chan struct{})
	m.newInstance = func() instance {
		return &fakeInstance{started: func(ctx context.Context) error {
			close(started)
			select {
			case <-unblock:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}}
	}
	ctx1, cancel1 := context.WithCancel(t.Context())
	errCh := make(chan error, 1)
	go func() { _, err := m.OpenTab(ctx1, 1); errCh <- err }()
	<-started

	tabCh := make(chan *Tab, 1)
	go func() {
		tab, err := m.OpenTab(t.Context(), 1)
		if err != nil {
			t.Errorf("second caller failed: %v", err)
		}
		tabCh <- tab
	}()

	// 等第二个调用方加入同一会话的引用计数后再取消第一个。
	for {
		m.mu.Lock()
		refs := m.sessions[1].refs
		m.mu.Unlock()
		if refs == 2 {
			break
		}
	}
	cancel1()
	if err := <-errCh; err == nil {
		t.Fatal("expected first caller cancellation")
	}
	close(unblock)
	tab := <-tabCh
	if tab == nil || !tab.Active() {
		t.Fatal("second caller did not receive an active tab")
	}
	_ = tab.Close()
}

func TestConcurrencyAndShutdown(t *testing.T) {
	m := testManager(t, nil)
	var removed atomic.Int32
	m.newInstance = func() instance {
		return &fakeInstance{removed: func() error {
			removed.Add(1)
			return nil
		}}
	}
	ctx := t.Context()
	var wg sync.WaitGroup
	const users = 20
	for i := range users {
		wg.Go(func() {
			if _, err := m.OpenTab(ctx, int64(i+1)); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if len(m.sessions) != users {
		t.Fatalf("expected %d independent sessions, got %d", users, len(m.sessions))
	}
	m.Close()
	if len(m.sessions) != 0 || removed.Load() != users {
		t.Fatal("shutdown did not remove every container")
	}
	if _, err := m.OpenTab(ctx, 1); !errors.Is(err, ErrBusy) {
		t.Fatal("accepted a new session after shutdown")
	}
}

func TestClosedTabCannotReacquirePage(t *testing.T) {
	ctx := t.Context()
	m := testManager(t, nil)
	tab := openTestTab(t, m, ctx)
	if _, err := tab.Do(ctx, ActionClose, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := tab.Do(ctx, ActionOpen, "", ""); err == nil {
		t.Fatal("agent reopened a closed tab")
	}
	if _, err := tab.Manual(ctx, Input{Kind: InputFrame}); err == nil {
		t.Fatal("sidebar reopened a closed tab")
	}
	if len(m.sessions) != 0 {
		t.Fatal("closed tab acquired a new session")
	}
}

func TestSessionReleasedOnCommunicationFailure(t *testing.T) {
	for _, op := range []commandOp{commandOp(ActionSnapshot), opManual} {
		t.Run(string(op), func(t *testing.T) {
			m := testManager(t, nil)
			m.newInstance = func() instance { return &fakeInstance{failOp: op} }
			ctx := t.Context()
			b := openTestTab(t, m, ctx)
			switch op {
			case commandOp(ActionSnapshot):
				if _, err := b.Do(ctx, ActionSnapshot, "", ""); err == nil {
					t.Fatal("expected snapshot failure")
				}
			case opManual:
				if _, err := b.Manual(ctx, Input{Kind: InputFrame}); err == nil {
					t.Fatal("expected frame failure")
				}
			}
			if len(m.sessions) != 0 {
				t.Fatal("communication failure left a session behind")
			}
		})
	}
}

// 同一用户并发开启多个标签页，网站状态只加载一次，且相同内容不重复落库。
func TestConcurrentTabsShareProfile(t *testing.T) {
	profiles := newFixtureProfileStore()
	m := testManager(t, profiles)
	m.newInstance = func() instance {
		return &fakeInstance{
			state: json.RawMessage(`{"cookies":[{"name":"a","value":"1"}],"origins":[]}`),
		}
	}
	ctx := t.Context()
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 12 {
		wg.Go(func() {
			<-start
			tab, err := m.OpenTab(ctx, 1)
			if err != nil {
				t.Error(err)
				return
			}
			t.Cleanup(func() { tab.Close() })
			if _, err := tab.Do(ctx, ActionOpen, "https://docs.example", ""); err != nil {
				t.Error(err)
			}
		})
	}
	close(start)
	wg.Wait()
	if profiles.loads.Load() != 1 || profiles.saves.Load() != 1 {
		t.Fatalf("loads=%d saves=%d", profiles.loads.Load(), profiles.saves.Load())
	}
}
