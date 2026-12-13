package core

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestEventBusLocalPubSub(t *testing.T) {
	bus := NewEventBus(nil)

	ch1, cancel1, err := bus.Subscribe(context.Background(), 42)
	if err != nil {
		t.Fatalf("subscribe 1 failed: %v", err)
	}
	ch2, cancel2, err := bus.Subscribe(context.Background(), 42)
	if err != nil {
		t.Fatalf("subscribe 2 failed: %v", err)
	}

	want := ChatEventVO{ID: 101, Type: EventAnswer, BotID: 42, Payload: "hello"}
	bus.Publish(42, want)

	for i, ch := range []chan ChatEventVO{ch1, ch2} {
		select {
		case got := <-ch:
			if got.ID != want.ID || got.Payload != want.Payload || got.BotID != want.BotID {
				t.Fatalf("subscriber %d got %+v, want %+v", i, got, want)
			}
		case <-time.After(time.Second):
			t.Fatalf("subscriber %d timed out waiting for event", i)
		}
	}

	cancel1()
	cancel1() // 幂等取消不应 panic
	cancel2()

	bus.mu.Lock()
	remaining := len(bus.subs)
	bus.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("expected all subscriptions cleaned up, remaining=%d", remaining)
	}
}

// fakeRedisPubSub 是最小 RESP2 服务端，用于确定性验证 EventBus.Subscribe 会等待 Redis SUBSCRIBE 确认。
type fakeRedisPubSub struct {
	ln          net.Listener
	holdAck     chan struct{} // 非 nil 时，收到 SUBSCRIBE 后会阻塞到该 channel 关闭再回 ack
	subReceived chan string
	mu          sync.Mutex
	subConns    map[string][]net.Conn
}

func startFakeRedisPubSub(t *testing.T, holdAck chan struct{}) *fakeRedisPubSub {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen fake redis: %v", err)
	}
	srv := &fakeRedisPubSub{
		ln:          ln,
		holdAck:     holdAck,
		subReceived: make(chan string, 8),
		subConns:    make(map[string][]net.Conn),
	}
	t.Cleanup(func() {
		_ = ln.Close()
		srv.mu.Lock()
		for _, conns := range srv.subConns {
			for _, c := range conns {
				_ = c.Close()
			}
		}
		srv.mu.Unlock()
	})
	go srv.acceptLoop()
	return srv
}

func (s *fakeRedisPubSub) addr() string { return s.ln.Addr().String() }

func (s *fakeRedisPubSub) acceptLoop() {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return
		}
		go s.handleConn(conn)
	}
}

func (s *fakeRedisPubSub) handleConn(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	for {
		args, err := readRESPCommand(r)
		if err != nil {
			return
		}
		if len(args) == 0 {
			continue
		}
		cmd := strings.ToUpper(args[0])
		switch cmd {
		case "HELLO":
			// 强制回退 RESP2，避免 go-redis 切协议
			_, _ = io.WriteString(conn, "-ERR unknown command 'HELLO'\r\n")
		case "CLIENT", "PING":
			_, _ = io.WriteString(conn, "+OK\r\n")
		case "SUBSCRIBE":
			if len(args) < 2 {
				continue
			}
			chName := args[1]
			s.subReceived <- chName
			if s.holdAck != nil {
				<-s.holdAck
			}
			s.mu.Lock()
			s.subConns[chName] = append(s.subConns[chName], conn)
			s.mu.Unlock()
			_, _ = fmt.Fprintf(conn, "*3\r\n$9\r\nsubscribe\r\n$%d\r\n%s\r\n:1\r\n", len(chName), chName)
		case "PUBLISH":
			if len(args) < 3 {
				_, _ = io.WriteString(conn, ":0\r\n")
				continue
			}
			chName, payload := args[1], args[2]
			s.mu.Lock()
			targets := append([]net.Conn(nil), s.subConns[chName]...)
			s.mu.Unlock()
			frame := fmt.Sprintf("*3\r\n$7\r\nmessage\r\n$%d\r\n%s\r\n$%d\r\n%s\r\n", len(chName), chName, len(payload), payload)
			for _, tc := range targets {
				_, _ = io.WriteString(tc, frame)
			}
			_, _ = fmt.Fprintf(conn, ":%d\r\n", len(targets))
		case "UNSUBSCRIBE":
			chName := ""
			if len(args) >= 2 {
				chName = args[1]
			}
			_, _ = fmt.Fprintf(conn, "*3\r\n$11\r\nunsubscribe\r\n$%d\r\n%s\r\n:0\r\n", len(chName), chName)
		default:
			_, _ = io.WriteString(conn, "+OK\r\n")
		}
	}
}

func readRESPCommand(r *bufio.Reader) ([]string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimRight(line, "\r\n")
	if !strings.HasPrefix(line, "*") {
		return strings.Fields(line), nil
	}
	n, err := strconv.Atoi(line[1:])
	if err != nil {
		return nil, err
	}
	args := make([]string, 0, n)
	for range n {
		lenLine, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		lenLine = strings.TrimRight(lenLine, "\r\n")
		if !strings.HasPrefix(lenLine, "$") {
			return nil, fmt.Errorf("unexpected bulk header: %q", lenLine)
		}
		sz, err := strconv.Atoi(lenLine[1:])
		if err != nil {
			return nil, err
		}
		buf := make([]byte, sz+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		args = append(args, string(buf[:sz]))
	}
	return args, nil
}

func TestEventBusWaitsForRedisSubscribeAckBeforeReturning(t *testing.T) {
	holdAck := make(chan struct{})
	srv := startFakeRedisPubSub(t, holdAck)

	rdb := redis.NewClient(&redis.Options{
		Addr:     srv.addr(),
		Protocol: 2,
	})
	defer rdb.Close()

	bus := NewEventBus(rdb)

	type subResult struct {
		ch    chan ChatEventVO
		unsub func()
		err   error
	}
	resCh := make(chan subResult, 2)

	// 并发发起两个订阅，都必须等待同一个 Redis SUBSCRIBE 确认
	for range 2 {
		go func() {
			ch, unsub, err := bus.Subscribe(context.Background(), 7)
			resCh <- subResult{ch: ch, unsub: unsub, err: err}
		}()
	}

	select {
	case gotCh := <-srv.subReceived:
		if gotCh != "bot:events:7" {
			t.Fatalf("unexpected subscribe channel: %q", gotCh)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for Redis SUBSCRIBE command")
	}

	// 尚未发送 Redis SUBSCRIBE ack 时，Subscribe 不应提前返回
	select {
	case res := <-resCh:
		t.Fatalf("Subscribe returned before Redis SUBSCRIBE ack: %+v", res)
	case <-time.After(80 * time.Millisecond):
	}

	// 放行 Redis SUBSCRIBE ack
	close(holdAck)

	subs := make([]subResult, 0, 2)
	for range 2 {
		select {
		case res := <-resCh:
			if res.err != nil {
				t.Fatalf("Subscribe failed after ack: %v", res.err)
			}
			subs = append(subs, res)
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for Subscribe to return after ack")
		}
	}
	defer subs[0].unsub()
	defer subs[1].unsub()

	// 确认后立即 Publish，两个订阅者都应收到且保留 ID
	want := ChatEventVO{ID: 55, Type: EventAnswer, BotID: 7, Payload: "ack-ok"}
	raw, _ := json.Marshal(want)
	if err := rdb.Publish(context.Background(), "bot:events:7", raw).Err(); err != nil {
		t.Fatalf("redis publish failed: %v", err)
	}
	for i, s := range subs {
		select {
		case got := <-s.ch:
			if got.ID != want.ID || got.Payload != want.Payload {
				t.Fatalf("subscriber %d got %+v, want %+v", i, got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("subscriber %d timed out waiting for redis message", i)
		}
	}
}

func TestEventBusSubscribeCanceledWhileWaitingForAck(t *testing.T) {
	holdAck := make(chan struct{})
	defer close(holdAck)
	srv := startFakeRedisPubSub(t, holdAck)

	rdb := redis.NewClient(&redis.Options{
		Addr:     srv.addr(),
		Protocol: 2,
	})
	defer rdb.Close()

	bus := NewEventBus(rdb)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, _, err := bus.Subscribe(ctx, 99)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded, got %v", err)
	}

	bus.mu.Lock()
	subCount := len(bus.subs)
	redisSubCount := len(bus.redisSubs)
	bus.mu.Unlock()
	if subCount != 0 || redisSubCount != 0 {
		t.Fatalf("expected cleanup on cancel, subs=%d redisSubs=%d", subCount, redisSubCount)
	}
}
