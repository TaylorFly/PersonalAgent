package browser

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

type fakeInstance struct {
	failOp  commandOp
	started func(context.Context) error
	removed func() error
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
	return response{Text: "ok"}, nil
}

func testManager(t *testing.T) *Manager {
	m := newManager()
	m.newInstance = func() instance { return &fakeInstance{} }
	t.Cleanup(m.Close)
	return m
}

func TestLastTabRemovesContainer(t *testing.T) {
	m := testManager(t)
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
	original := first.page.session
	if sibling.page.session != original || sibling.page.id == first.page.id {
		t.Fatal("expected distinct tabs in the same session")
	}
	first.Close()
	if removed.Load() != 0 {
		t.Fatal("removed container while another tab was open")
	}
	if _, err := sibling.Do(ctx, ActionSnapshot, "", ""); err != nil {
		t.Fatal(err)
	}
	sibling.Close()
	if removed.Load() != 1 || len(m.sessionsByUser) != 0 {
		t.Fatal("last tab did not immediately release the container")
	}
	next := openTestTab(t, m, ctx)
	if next.page.session == original || next.page.session.container == original.container {
		t.Fatal("reopened a released container")
	}
}

func TestNewSessionDuringRemoval(t *testing.T) {
	m := testManager(t)
	removing, unblock := make(chan struct{}), make(chan struct{})
	m.newInstance = func() instance {
		return &fakeInstance{removed: func() error {
			close(removing)
			<-unblock
			return nil
		}}
	}
	first := openTestTab(t, m, t.Context())
	original := first.page.session
	go first.Close()
	<-removing
	defer close(unblock)

	// Docker 删除旧容器可能很慢，重新打开时不应等待或加入正在退出的会话。
	m.newInstance = func() instance { return &fakeInstance{} }
	next := openTestTab(t, m, t.Context())
	if next.page.session == original {
		t.Fatal("joined a session being removed")
	}
}

func TestCancelDuringStartup(t *testing.T) {
	m := testManager(t)
	started := make(chan struct{})
	m.newInstance = func() instance {
		return &fakeInstance{started: func(ctx context.Context) error { close(started); <-ctx.Done(); return ctx.Err() }}
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { _, err := m.NewTab(ctx, 2, nil, nil); done <- err }()
	<-started
	cancel()
	if err := <-done; err == nil {
		t.Fatal("expected cancellation")
	}
	if len(m.sessionsByUser) != 0 {
		t.Fatal("startup cancellation left a session behind")
	}
}

func TestConcurrencyAndShutdown(t *testing.T) {
	m := testManager(t)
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
			if _, err := m.NewTab(ctx, int64(i+1), nil, nil); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if len(m.sessionsByUser) != users {
		t.Fatalf("expected %d independent sessions, got %d", users, len(m.sessionsByUser))
	}
	m.Close()
	if len(m.sessionsByUser) != 0 || removed.Load() != users {
		t.Fatal("shutdown did not remove every container")
	}
	if _, err := m.NewTab(ctx, 1, nil, nil); !errors.Is(err, ErrBusy) {
		t.Fatal("accepted a new session after shutdown")
	}
}

func TestClosedTabCannotReacquirePage(t *testing.T) {
	ctx := t.Context()
	m := testManager(t)
	tab := openTestTab(t, m, ctx)
	if _, err := tab.Do(ctx, ActionClose, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := tab.Do(ctx, ActionOpen, "", ""); err == nil {
		t.Fatal("agent reopened a closed tab")
	}
	if _, err := tab.Control(ctx, Input{Kind: InputFrame}); err == nil {
		t.Fatal("sidebar reopened a closed tab")
	}
	if len(m.sessionsByUser) != 0 {
		t.Fatal("closed tab acquired a new session")
	}
}

func TestSessionReleasedOnCommunicationFailure(t *testing.T) {
	for _, op := range []commandOp{commandOp(ActionSnapshot), opManual} {
		t.Run(string(op), func(t *testing.T) {
			m := testManager(t)
			m.newInstance = func() instance { return &fakeInstance{failOp: op} }
			ctx := t.Context()
			b := openTestTab(t, m, ctx)
			switch op {
			case commandOp(ActionSnapshot):
				if _, err := b.Do(ctx, ActionSnapshot, "", ""); err == nil {
					t.Fatal("expected snapshot failure")
				}
			case opManual:
				if _, err := b.Control(ctx, Input{Kind: InputFrame}); err == nil {
					t.Fatal("expected frame failure")
				}
			}
			if len(m.sessionsByUser) != 0 {
				t.Fatal("communication failure left a session behind")
			}
		})
	}
}

// One profile writer even if all tabs start at the same time. Run with -race.
func TestConcurrentTabsShareProfile(t *testing.T) {
	m := testManager(t)
	ctx := t.Context()
	var wg sync.WaitGroup
	profiles := make([]fixtureProfile, 12)
	start := make(chan struct{})
	for i := range profiles {
		wg.Go(func() {
			<-start
			tab, err := m.NewTab(ctx, 1, nil, &profiles[i])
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
	loads, saves := 0, 0
	for _, p := range profiles {
		if p.loads == 0 && p.saves != 0 {
			t.Fatal("saved using a second profile")
		}
		loads += p.loads
		saves += p.saves
	}
	if loads != 1 || saves != len(profiles) {
		t.Fatalf("loads=%d saves=%d", loads, saves)
	}
}
