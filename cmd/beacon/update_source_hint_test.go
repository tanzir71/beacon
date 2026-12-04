package main

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/platform/updatecheck"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

func TestUpdateMonitorRechecksWhenReviewedSourceBecomesReadySmoke(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	changes := make(chan struct{}, 1)
	first := make(chan struct{})
	notices := make(chan dashboard.UpdateNotice, 1)
	done := make(chan struct{})
	var calls atomic.Int32
	go func() {
		defer close(done)
		monitorUpdates(ctx, "1.0.0", &atomic.Pointer[dashboard.UpdateNotice]{}, func(value dashboard.UpdateNotice) { notices <- value }, nil, func() bool { return true }, nil,
			func(context.Context, updatecheck.Options) (updatecheck.Notification, error) {
				if calls.Add(1) == 1 {
					close(first)
					return updatecheck.Notification{}, context.Canceled // Initial source/store unavailable.
				}
				return updatecheck.Notification{Available: true, Version: "1.1.0", URL: "https://releases.example/tag/v1.1.0"}, nil
			}, changes)
	}()
	select {
	case <-first:
	case <-time.After(time.Second):
		t.Fatal("initial check did not run")
	}
	changes <- struct{}{}
	select {
	case value := <-notices:
		if !value.Available || value.Version != "1.1.0" || calls.Load() != 2 {
			t.Fatal("source hint did not publish the current result", value, calls.Load())
		}
	case <-time.After(time.Second):
		t.Fatal("approved source waited for the daily timer")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("update monitor did not join")
	}
}
