package drivers

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

type fakeDriver struct {
	active    atomic.Int32
	maxActive atomic.Int32
	delay     time.Duration
}

func (f *fakeDriver) record() {
	cur := f.active.Add(1)
	for {
		prev := f.maxActive.Load()
		if cur <= prev || f.maxActive.CompareAndSwap(prev, cur) {
			break
		}
	}
	time.Sleep(f.delay)
	f.active.Add(-1)
}

func (f *fakeDriver) SetPortState(_ context.Context, _ string, _ bool) error {
	f.record()
	return nil
}

func (f *fakeDriver) SetAccessVlan(_ context.Context, _ string, _ int) error {
	f.record()
	return nil
}

func (f *fakeDriver) SaveConfig(_ context.Context) error {
	f.record()
	return nil
}

func (f *fakeDriver) GetRunningConfig(_ context.Context) (string, error) {
	f.record()
	return "mock config", nil
}

func TestManagerSerializesPerDeviceCommands(t *testing.T) {
	mgr := NewManager(2 * time.Second)
	fd := &fakeDriver{delay: 40 * time.Millisecond}
	mgr.Register("switch-2960", fd)

	done := make(chan error, 3)
	for range 3 {
		go func() {
			done <- mgr.Execute(context.Background(), "switch-2960", func(ctx context.Context, d NetworkDriver) error {
				return d.SetPortState(ctx, "Fa0/1", true)
			})
		}()
	}

	for range 3 {
		if err := <-done; err != nil {
			t.Fatalf("unexpected execute error: %v", err)
		}
	}
	if got := fd.maxActive.Load(); got != 1 {
		t.Fatalf("expected max concurrency 1 per device, got %d", got)
	}
}

func TestStripTelnetIAC(t *testing.T) {
	in := []byte{telnetIAC, telnetDO, 24, telnetIAC, telnetWILL, 1, 'U', 's', 'e', 'r', ':'}
	data, reply := stripTelnetIAC(in)
	if string(data) != "User:" {
		t.Fatalf("expected stripped data %q, got %q", "User:", string(data))
	}
	expectedReply := []byte{telnetIAC, telnetWONT, 24, telnetIAC, telnetDONT, 1}
	if string(reply) != string(expectedReply) {
		t.Fatalf("unexpected telnet reply bytes: %v", reply)
	}
}
