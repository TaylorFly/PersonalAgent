package browser

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"sync"
	"syscall"
	"time"
)

type Config struct {
	Locale   string
	Timezone string
	Image    string
	Limit    int
	Idle     time.Duration
	Seccomp  string
}

const MaxStateBytes = 2 << 20

type command struct {
	Input *Input          `json:"input,omitempty"`
	Ref   string          `json:"ref,omitempty"`
	State json.RawMessage `json:"state,omitempty"`
	Op    string          `json:"op"`
	ID    string          `json:"id"`
	Value string          `json:"value,omitempty"`
	Until int64           `json:"until,omitempty"`
}
type response struct {
	Warning        string          `json:"warning"`
	Origin         string          `json:"origin"`
	ProfileVersion int             `json:"profileVersion"`
	State          json.RawMessage `json:"state"`
	Text           string          `json:"text"`
	Image          []byte          `json:"image"`
	Error          string          `json:"error"`
}
type instance interface {
	start(context.Context) error
	call(context.Context, command) (response, error)
	remove() error
}
type slot struct {
	instance
	user       int64
	born, idle time.Time
	uses       int
	closing    bool
	removing   bool
}

type Manager struct {
	cfg     Config
	create  func() instance
	lock    *os.File
	mu      sync.Mutex
	slots   map[*slot]bool
	queue   []*waiter
	change  chan struct{}
	stopped bool
	paused  bool
	stop    chan struct{}
	done    chan struct{}
	tasks   sync.WaitGroup
}
type waiter struct{ user int64 }

func newManager(cfg Config) *Manager {
	return &Manager{
		cfg: cfg, slots: map[*slot]bool{},
		change: make(chan struct{}), stop: make(chan struct{}), done: make(chan struct{}),
	}
}
func (m *Manager) notify() { close(m.change); m.change = make(chan struct{}) }

var ErrBusy = errors.New("BROWSER_BUSY：浏览器繁忙，请稍后再试，本轮不要重试")

func (m *Manager) acquire(ctx context.Context, user int64) (*slot, error) {
	began := time.Now()
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	w := &waiter{user}
	m.mu.Lock()
	m.queue = append(m.queue, w)
	defer func() {
		for i, item := range m.queue {
			if item == w {
				m.queue = append(m.queue[:i], m.queue[i+1:]...)
				break
			}
		}
		m.notify()
		m.mu.Unlock()
	}()
	for !m.stopped && ctx.Err() == nil {
		var idle *slot
		busy := map[int64]bool{}
		for s := range m.slots {
			if s.closing || s.idle.IsZero() {
				busy[s.user] = true
				continue
			}
			if time.Since(s.idle) >= m.cfg.Idle || time.Since(s.born) >= 15*time.Minute {
				m.discard(s)
				busy[s.user] = true
				continue
			}
			idle = s // at most one warm slot
		}
		for _, next := range m.queue {
			if busy[next.user] {
				continue
			}
			if w != next || m.paused {
				break
			}
			if idle != nil && idle.user == user {
				idle.idle = time.Time{}
				idle.uses++
				m.tasks.Add(1)
				return idle, nil
			}
			if len(m.slots) < m.cfg.Limit {
				s := &slot{instance: m.create(), user: user, born: time.Now(), uses: 1}
				m.slots[s] = true
				m.tasks.Add(1)
				return s, nil
			}
			if idle != nil {
				m.discard(idle)
			}
			break
		}
		ch := m.change
		m.mu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
		}
		m.mu.Lock()
	}
	slog.Warn("浏览器申请未获分配", "wait", time.Since(began), "slots", len(m.slots), "queue", len(m.queue))
	return nil, ErrBusy
}

// Caller holds mu. Keep charging the slot until Docker confirms removal.
func (m *Manager) discard(s *slot) {
	if s.removing {
		return
	}
	s.closing, s.removing = true, true
	go func() {
		began := time.Now()
		err := s.remove()
		m.mu.Lock()
		defer m.mu.Unlock()
		s.removing = false
		if err == nil {
			delete(m.slots, s)
			slog.Debug("浏览器已销毁", "slots", len(m.slots), "uses", s.uses, "duration", time.Since(began))
		} else {
			slog.Warn("浏览器回收失败，保留配额等待重试", "err", err)
		}
		m.notify()
	}()
}

func (m *Manager) release(s *slot, reusable bool) {
	defer m.tasks.Done()
	m.mu.Lock()
	defer m.mu.Unlock()
	if !reusable || m.stopped || m.paused || m.cfg.Idle <= 0 || s.uses >= 20 || time.Since(s.born) >= 15*time.Minute {
		m.discard(s)
	} else {
		for old := range m.slots {
			if !old.idle.IsZero() && !old.closing {
				m.discard(old)
			}
		}
		s.idle = time.Now()
	}
	m.notify()
}

func (m *Manager) sweep() {
	defer close(m.done)
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-m.stop:
			return
		case <-tick.C:
			m.maintain(memoryUsage())
		}
	}
}

func (m *Manager) maintain(pressure int) {
	m.mu.Lock()
	if pressure >= 90 {
		m.paused = true
	} else if pressure < 75 {
		m.paused = false
	}
	idle, closing := 0, 0
	for s := range m.slots {
		if s.closing || !s.idle.IsZero() && (pressure >= 80 || time.Since(s.idle) >= m.cfg.Idle || time.Since(s.born) >= 15*time.Minute) {
			m.discard(s)
		}
		if s.closing {
			closing++
		} else if !s.idle.IsZero() {
			idle++
		}
	}
	if len(m.slots) > 0 || m.paused {
		slog.Debug("浏览器资源池", "active", len(m.slots)-idle-closing, "idle", idle, "closing", closing, "waiting", len(m.queue), "memoryPct", pressure, "paused", m.paused)
	}
	m.notify()
	m.mu.Unlock()
}

func (m *Manager) Close() {
	m.mu.Lock()
	if m.stopped {
		m.mu.Unlock()
		return
	}
	m.stopped = true
	close(m.stop)
	m.notify()
	m.mu.Unlock()
	<-m.done
	// A running task may be waiting on a model. Revoke its container too.
	m.mu.Lock()
	for s := range m.slots {
		if !s.idle.IsZero() || s.closing {
			m.discard(s)
		}
	}
	m.mu.Unlock()
	m.tasks.Wait()
	timeout := time.After(8 * time.Second)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.lock != nil {
		defer m.lock.Close()
	}
	for len(m.slots) > 0 {
		ch := m.change
		m.mu.Unlock()
		select {
		case <-ch:
		case <-timeout:
			m.mu.Lock()
			slog.Warn("浏览器停机回收超时")
			return
		}
		m.mu.Lock()
	}
}

func lockNode(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func sessionID() string { return rand.Text() }
