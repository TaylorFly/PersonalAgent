package browser

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeInstance struct {
	failOp  string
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
	m := newManager(Config{Limit: 1, Idle: time.Minute})
	m.create = func() instance { return &fakeInstance{} }
	go m.sweep()
	t.Cleanup(m.Close)
	return m
}
func valid(context.Context) (time.Time, error) { return time.Now().Add(time.Minute), nil }
func waitFor(t *testing.T, m *Manager, ready func() bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	for {
		m.mu.Lock()
		ok, ch := ready(), m.change
		m.mu.Unlock()
		if ok {
			return
		}
		select {
		case <-ch:
		case <-ctx.Done():
			t.Fatal("pool state timeout")
		}
	}
}
func TestReuseAndEviction(t *testing.T) {
	m := testManager(t)
	ctx := t.Context()
	first := m.Session(ctx, 1, valid, nil, nil)
	job, cancelJob := context.WithCancel(ctx)
	defer cancelJob()
	if _, err := first.Do(job, "open", "https://docs.example", ""); err != nil {
		t.Fatal(err)
	}
	slot1, id := first.s, first.id
	cancelJob() // Worker cancellation between actions leaves the browser session intact.
	first.Close()
	second := m.Session(ctx, 1, valid, nil, nil)
	if _, err := second.Do(ctx, "open", "https://docs.example", ""); err != nil {
		t.Fatal(err)
	}
	if second.s != slot1 || second.id == id {
		t.Fatal("expected new session in same container")
	}
	first.Close()
	blocked, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	if _, err := m.acquire(blocked, 1); !errors.Is(err, ErrBusy) {
		t.Fatalf("expected busy, got %v", err)
	}
	second.Close()
	third := m.Session(ctx, 2, valid, nil, nil)
	if _, err := third.Do(ctx, "open", "https://docs.example", ""); err != nil {
		t.Fatal(err)
	}
	if third.s == slot1 {
		t.Fatal("process shared across users")
	}
	third.Close()
}

func TestCancelDuringStartup(t *testing.T) {
	m := testManager(t)
	started := make(chan struct{})
	m.create = func() instance {
		return &fakeInstance{started: func(ctx context.Context) error { close(started); <-ctx.Done(); return ctx.Err() }}
	}
	ctx, cancel := context.WithCancel(t.Context())
	b := m.Session(ctx, 2, valid, nil, nil)
	done := make(chan error, 1)
	go func() { _, err := b.Do(ctx, "open", "https://docs.example", ""); done <- err }()
	<-started
	cancel()
	if err := <-done; err == nil {
		t.Fatal("expected cancellation")
	}
	waitFor(t, m, func() bool { return len(m.slots) == 0 })
}

func TestDeletionFailureRetainsSlot(t *testing.T) {
	m := testManager(t)
	var calls atomic.Int32
	m.create = func() instance {
		return &fakeInstance{removed: func() error {
			if calls.Add(1) == 1 {
				return errors.New("offline")
			}
			return nil
		}}
	}
	s, err := m.acquire(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	m.release(s, false)
	waitFor(t, m, func() bool { return s.closing && !s.removing })
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, err = m.acquire(ctx, 2); !errors.Is(err, ErrBusy) {
		t.Fatal("reallocated before removal")
	}
	m.maintain(0)
	waitFor(t, m, func() bool { return len(m.slots) == 0 })
}

func TestPressureAndExpiry(t *testing.T) {
	m := testManager(t)
	for _, pressure := range []int{90, 0} {
		s, err := m.acquire(t.Context(), 1)
		if err != nil {
			t.Fatal(err)
		}
		m.release(s, true)
		if pressure == 0 {
			m.mu.Lock()
			s.idle = time.Now().Add(-2 * time.Minute)
			m.mu.Unlock()
		}
		m.maintain(pressure)
		waitFor(t, m, func() bool { return len(m.slots) == 0 })
		if m.paused != (pressure == 90) {
			t.Fatal("unexpected pressure state")
		}
		m.maintain(0)
	}
}

func TestConcurrencyAndShutdown(t *testing.T) {
	m := testManager(t)
	m.cfg.Limit = 2
	ctx := t.Context()
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			b := m.Session(ctx, int64(i%3+1), valid, nil, nil)
			defer b.Close()
			if _, err := b.Do(ctx, "open", "https://docs.example", ""); err != nil {
				t.Error(err)
			}
			m.mu.Lock()
			defer m.mu.Unlock()
			if len(m.slots) > 2 {
				t.Error("too many containers")
			}
		})
	}
	wg.Wait()
	active := m.Session(ctx, 1, valid, nil, nil)
	if _, err := active.Do(ctx, "open", "https://docs.example", ""); err != nil {
		t.Fatal(err)
	}
	m.Close()
	if len(m.slots) != 0 {
		t.Fatal("shutdown leaked containers")
	}
}

func TestInvalidLease(t *testing.T) {
	m := testManager(t)
	var expired atomic.Bool
	b := m.Session(t.Context(), 1, func(ctx context.Context) (time.Time, error) {
		if expired.Load() {
			return time.Time{}, nil
		}
		return valid(ctx)
	}, nil, nil)
	if _, err := b.Do(t.Context(), "open", "https://docs.example", ""); err != nil {
		t.Fatal(err)
	}
	expired.Store(true)
	if _, err := b.Do(t.Context(), "snapshot", "", ""); err == nil {
		t.Fatal("expired lease accepted")
	}
	waitFor(t, m, func() bool { return len(m.slots) == 0 })
}

func TestPageReleaseAllowsReopenUntilSessionClose(t *testing.T) {
	ctx := t.Context()
	session := testManager(t).Session(ctx, 1, valid, nil, nil)
	for _, op := range []string{"open", "close", "open"} {
		if _, err := session.Do(ctx, op, "", ""); err != nil {
			t.Fatalf("%s: %v", op, err)
		}
	}
	session.Close()
	if _, err := session.Do(ctx, "open", "", ""); err == nil {
		t.Fatal("agent reopened a closed session")
	}
	if _, err := session.Control(ctx, Input{Kind: "frame"}); err == nil {
		t.Fatal("sidebar reopened a closed session")
	}
}

func TestSessionDiscardsContainerOnCommunicationFailure(t *testing.T) {
	for _, op := range []string{"snapshot", "manual", "close"} {
		t.Run(op, func(t *testing.T) {
			m := testManager(t)
			m.create = func() instance { return &fakeInstance{failOp: op} }
			ctx := t.Context()
			b := m.Session(ctx, 1, valid, nil, nil)
			if _, err := b.Do(ctx, "open", "https://docs.example", ""); err != nil {
				t.Fatal(err)
			}
			switch op {
			case "snapshot":
				if _, err := b.Do(ctx, op, "", ""); err == nil {
					t.Fatal("expected snapshot failure")
				}
			case "manual":
				if _, err := b.Control(ctx, Input{Kind: "frame"}); err == nil {
					t.Fatal("expected frame failure")
				}
			}
			b.Close()
			waitFor(t, m, func() bool { return len(m.slots) == 0 })
		})
	}
}
