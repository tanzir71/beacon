// Package activity observes OS power and input state without changing it.
// One Events-owned sampler supplies fresh, read-only keepalive decisions.
package activity

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
)

// State contains only local activity/power facts, without input events or names.
// Unknown facts never grant a keepalive allowance.
type State struct {
	PowerKnown    bool
	OnBattery     bool
	ActivityKnown bool
	Idle          bool
}

// Monitor owns a single bounded OS probe at a time for one Run invocation.
type Monitor struct {
	probe  func(context.Context) State
	runMu  sync.Mutex
	mu     sync.Mutex
	active *scope
}

type scope struct {
	ctx   context.Context
	state State
	at    time.Time
}

var errAlreadyRunning = errors.New("activity observation is already running")

// NewMonitor performs no I/O, clock read, worker launch or OS query.
func NewMonitor() *Monitor { return newMonitor(readNativeState) }

func newMonitor(probe func(context.Context) State) *Monitor { return &Monitor{probe: probe} }

// Run samples OS state until cancellation and joins each probe before returning.
// Query failure publishes unknown state, rather than retaining a positive fact.
func (m *Monitor) Run(ctx context.Context) error {
	if !m.runMu.TryLock() {
		return errAlreadyRunning
	}
	defer m.runMu.Unlock()
	if ctx.Err() != nil {
		return nil
	}
	a := &scope{ctx: ctx}
	m.mu.Lock()
	m.active = a
	m.mu.Unlock()
	defer func() { m.mu.Lock(); m.active = nil; m.mu.Unlock() }()
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-timer.C:
			m.sample(a)
			timer.Reset(time.Duration(policy.Internet().ActivityPollMillis) * time.Millisecond)
		}
	}
}

func (m *Monitor) sample(a *scope) {
	observed := time.Now()
	ctx, cancel := context.WithTimeout(a.ctx, time.Duration(policy.Internet().ActivityProbeMillis)*time.Millisecond)
	defer cancel()
	state := func() (state State) {
		defer func() {
			if recover() != nil {
				state = State{}
			}
		}()
		return m.probe(ctx)
	}()
	if ctx.Err() != nil {
		state = State{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active == a && a.ctx.Err() == nil {
		a.state, a.at = state, observed
	}
}

func allowsKeepalive(state State, observed, now time.Time) bool {
	if observed.IsZero() || now.Before(observed) || now.UnixMilli() < observed.UnixMilli() {
		return false
	}
	fresh := time.Duration(policy.Internet().ActivityFreshMillis) * time.Millisecond
	if now.Sub(observed) > fresh || now.UnixMilli()-observed.UnixMilli() > fresh.Milliseconds() {
		return false
	}
	return state.PowerKnown && state.ActivityKnown && (!state.OnBattery || !state.Idle)
}

// KeepaliveAllowed reads the current invocation's cached observation only.
// Stop, query failure, clock rollback, staleness and unknown facts fail closed.
func (m *Monitor) KeepaliveAllowed() bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.active != nil && m.active.ctx.Err() == nil && allowsKeepalive(m.active.state, m.active.at, time.Now())
}
