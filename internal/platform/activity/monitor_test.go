package activity

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestMonitorDoesNoWorkUntilRunAndJoinsBeforeRestart(t *testing.T) {
	var calls atomic.Int32
	entered := make(chan struct{}, 2)
	exited := make(chan struct{}, 2)
	m := newMonitor(func(ctx context.Context) State {
		calls.Add(1)
		entered <- struct{}{}
		<-ctx.Done()
		exited <- struct{}{}
		return State{PowerKnown: true, ActivityKnown: true}
	})
	if calls.Load() != 0 || m.KeepaliveAllowed() {
		t.Fatal("constructor sampled or authorized activity")
	}
	for range 2 {
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- m.Run(ctx) }()
		select {
		case <-entered:
		case <-time.After(time.Second):
			cancel()
			if err := <-done; err != nil {
				t.Error(err)
			}
			t.Fatal("monitor did not own a sample")
		}
		if m.KeepaliveAllowed() {
			t.Fatal("unfinished sample authorized keepalive")
		}
		if err := m.Run(t.Context()); err == nil {
			t.Fatal("overlapping activity owner accepted")
		}
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(time.Second):
			t.Fatal("monitor did not join canceled probe")
		}
		select {
		case <-exited:
		default:
			t.Fatal("Run returned before its sample")
		}
		if m.KeepaliveAllowed() {
			t.Fatal("stopped monitor retained allowance")
		}
	}
	if calls.Load() != 2 {
		t.Fatal("unexpected activity work", calls.Load())
	}
}

func TestActivityPolicyRequiresFreshKnownPowerAndInput(t *testing.T) {
	now := time.Now()
	for _, test := range []struct {
		name  string
		state State
		want  bool
	}{
		{"active on AC", State{PowerKnown: true, ActivityKnown: true}, true},
		{"idle on AC", State{PowerKnown: true, ActivityKnown: true, Idle: true}, true},
		{"active on battery", State{PowerKnown: true, ActivityKnown: true, OnBattery: true}, true},
		{"idle on battery", State{PowerKnown: true, ActivityKnown: true, OnBattery: true, Idle: true}, false},
		{"unknown power", State{ActivityKnown: true}, false},
		{"unknown input", State{PowerKnown: true}, false},
		{"unknown", State{}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := allowsKeepalive(test.state, now, now); got != test.want {
				t.Fatal(got, test.want)
			}
			if allowsKeepalive(test.state, now, now.Add(11*time.Second)) {
				t.Fatal("stale sample authorized keepalive")
			}
			if allowsKeepalive(test.state, now, now.Add(-time.Millisecond)) {
				t.Fatal("future sample authorized keepalive")
			}
			if allowsKeepalive(test.state, time.Time{}, now) {
				t.Fatal("missing sample authorized keepalive")
			}
		})
	}
}

func TestFailedNativeObservationCannotRetainPreviousActivity(t *testing.T) {
	var calls atomic.Int32
	m := newMonitor(func(context.Context) State {
		if calls.Add(1) == 1 {
			return State{PowerKnown: true, ActivityKnown: true}
		}
		panic("failed OS query")
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	a := &scope{ctx: ctx}
	m.mu.Lock()
	m.active = a
	m.mu.Unlock()
	m.sample(a)
	if !m.KeepaliveAllowed() {
		t.Fatal("fresh known sample did not authorize keepalive")
	}
	m.sample(a)
	if m.KeepaliveAllowed() {
		t.Fatal("failed query reused old positive activity")
	}
}
