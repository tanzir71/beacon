package events

import (
	"context"
	"sync"
	"sync/atomic"

	"fiatjaf.com/nostr"
)

// Bulk validation may cover many persisted packets, but readiness/commit/export
// must await EVERY signature. Four workers and four queued events bound CPU and
// memory; transaction/identity/row validation remains with the caller. No
// constructor I/O. Manual callers also hold their invocation's offline slot.
type startupVerifier struct {
	ctx       context.Context
	cancel    context.CancelFunc
	jobs      chan nostr.Event
	wg        sync.WaitGroup
	invalid   atomic.Bool
	closeOnce sync.Once
}

func newStartupVerifier(ctx context.Context) *startupVerifier {
	return newStartupVerifierWith(ctx, startupSignature)
}

func newStartupVerifierWith(ctx context.Context, signature func(nostr.Event) bool) *startupVerifier {
	ctx, cancel := context.WithCancel(ctx)
	v := &startupVerifier{ctx: ctx, cancel: cancel, jobs: make(chan nostr.Event, MaxDeliveryPaths)}
	for range MaxDeliveryPaths {
		v.wg.Add(1)
		go func() {
			defer v.wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case event, ok := <-v.jobs:
					if !ok {
						return
					}
					if !signature(event) {
						v.invalid.Store(true)
					}
				}
			}
		}()
	}
	return v
}

func startupSignature(event nostr.Event) (valid bool) {
	defer func() {
		if recover() != nil {
			valid = false
		}
	}()
	return event.VerifySignature()
}

func (v *startupVerifier) verify(event nostr.Event) bool {
	if v.invalid.Load() || v.ctx.Err() != nil {
		return false
	}
	select {
	case <-v.ctx.Done():
		return false
	case v.jobs <- event:
		return true
	}
}

func (v *startupVerifier) finish() error {
	v.closeOnce.Do(func() { close(v.jobs) })
	v.wg.Wait()
	if v.ctx.Err() != nil {
		return v.ctx.Err()
	}
	if v.invalid.Load() {
		return ErrStore
	}
	return nil
}

func (v *startupVerifier) close() { v.cancel(); _ = v.finish() }
