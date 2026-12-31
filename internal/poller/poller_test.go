package poller

import (
	"testing"
	"time"
)

func TestComputeBpsNormalAndWrapAround(t *testing.T) {
	t0 := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	t1 := t0.Add(5 * time.Second)

	// Normal delta: 1000 bytes in 5s = 1600 bps
	if got := computeBps(2000, 3000, t0, t1); got != 1600 {
		t.Fatalf("expected 1600 bps, got %d", got)
	}

	// 32-bit wrap-around: (maxUint32 - (maxUint32-99)) + 900 + 1 = 1000 bytes in 5s = 1600 bps
	prev := maxUint32 - 99
	curr := uint64(900)
	if got := computeBps(prev, curr, t0, t1); got != 1600 {
		t.Fatalf("expected 1600 bps on wrap-around, got %d", got)
	}
}

func TestParsePingLatencyMs(t *testing.T) {
	cases := []struct {
		name   string
		output string
		want   float64
		ok     bool
	}{
		{
			name:   "linux",
			output: "64 bytes from 192.168.100.1: icmp_seq=1 ttl=64 time=1.42 ms",
			want:   1.42,
			ok:     true,
		},
		{
			name:   "windows_lt1",
			output: "Reply from 192.168.100.1: bytes=32 time<1ms TTL=64",
			want:   1,
			ok:     true,
		},
		{
			name:   "no_match",
			output: "Request timed out.",
			want:   0,
			ok:     false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parsePingLatencyMs(tc.output)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("got (%v, %v), want (%v, %v)", got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestSSEHubBroadcastAndUnsubscribe(t *testing.T) {
	hub := NewSSEHub()
	ch, unsub := hub.Subscribe()

	hub.Broadcast([]byte(`{"ok":true}`))

	select {
	case msg := <-ch:
		if string(msg) != `{"ok":true}` {
			t.Fatalf("unexpected message: %s", string(msg))
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for broadcast")
	}

	// Double unsubscribe must not panic.
	unsub()
	unsub()

	// Broadcast after unsubscribe must not panic.
	hub.Broadcast([]byte(`{"after":true}`))
}
