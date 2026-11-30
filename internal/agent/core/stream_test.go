package core

import (
	"testing"
	"time"
)

func TestEventBusLocalPubSub(t *testing.T) {
	bus := NewEventBus(nil)

	ch1, cancel1 := bus.Subscribe(42)
	ch2, cancel2 := bus.Subscribe(42)

	want := ChatEventVO{Type: EventAnswer, BotID: 42, Payload: "hello"}
	bus.Publish(42, want)

	for i, ch := range []chan ChatEventVO{ch1, ch2} {
		select {
		case got := <-ch:
			if got.Payload != want.Payload || got.BotID != want.BotID {
				t.Fatalf("subscriber %d got %+v, want %+v", i, got, want)
			}
		case <-time.After(time.Second):
			t.Fatalf("subscriber %d timed out waiting for event", i)
		}
	}

	cancel1()
	cancel2()

	bus.mu.Lock()
	remaining := len(bus.subs)
	bus.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("expected all subscriptions cleaned up, remaining=%d", remaining)
	}
}
