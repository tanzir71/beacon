package internet

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestTrafficChangeAbandonsOnlyUnstartedFunding(t *testing.T) {
	b := policy.NewTrafficBudget()
	hold, _ := b.Reserve(policy.Internet().SocketBytesMinute)
	defer hold(policy.Internet().SocketBytesMinute)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	c := &Client{ctx: ctx, owner: &Transport{traffic: b, allowed: func() bool { return true }}, trafficGate: make(chan struct{}, 1)}
	c.succeeded.Store(true)
	changes := make(chan struct{})
	var called atomic.Int32
	done := make(chan error, 1)
	go func() {
		done <- c.WithTrafficAllowanceUntilChange(ctx, 1024, true, changes, func(context.Context) error { called.Add(1); return nil })
	}()
	joined := false
	t.Cleanup(func() {
		cancel()
		if !joined {
			if err := <-done; err != nil && !errors.Is(err, ErrAdmission) {
				t.Errorf("funding cleanup: %v", err)
			}
		}
	})
	until := time.Now().Add(time.Second)
	for b.Snapshot().WaitingExchanges != 1 {
		if time.Now().After(until) {
			t.Fatal("funding request did not queue")
		}
		time.Sleep(time.Millisecond)
	}
	close(changes)
	select {
	case err := <-done:
		joined = true
		if err == nil {
			t.Fatal("obsolete funding claimed execution")
		}
	case <-time.After(time.Second):
		t.Fatal("local change did not release funding wait")
	}
	if called.Load() != 0 || b.Snapshot().WaitingExchanges != 0 {
		t.Fatal("obsolete work ran or retained its queue position")
	}
	hold(policy.Internet().SocketBytesMinute)
	changes = make(chan struct{})
	err := c.WithTrafficAllowanceUntilChange(ctx, 1024, true, changes, func(op context.Context) error {
		close(changes)
		if op.Err() != nil {
			t.Fatal("local change cancelled started I/O")
		}
		called.Add(1)
		return nil
	})
	if err != nil || called.Load() != 1 || b.Snapshot().PendingBytes != 0 {
		t.Fatal("started funded work did not complete normally", err, b.Snapshot())
	}
}
