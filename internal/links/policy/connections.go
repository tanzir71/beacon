package policy

import (
	"context"
	"sync"
)

// ConnectionKind accounts for every owned socket, including pending handshakes.
type ConnectionKind uint8

// Categories share one ordinary cap; WSS Internet additionally has a four-slot cap.
const (
	LANConnection ConnectionKind = iota
	InternetConnection
	AuxiliaryConnection
	PeerInternetConnection
)

// ConnectionCounts is aggregate admission state, without identities/addresses.
type ConnectionCounts struct{ Total, Internet, PeerInternet int }

// ConnectionBudget is shared across service restarts and transport families.
type ConnectionBudget struct {
	mu                            sync.Mutex
	total, internet, peerInternet int
	lighthouse                    context.Context
}

// NewConnectionBudget allocates counters only and performs no I/O.
func NewConnectionBudget() *ConnectionBudget { return &ConnectionBudget{} }

// Acquire never opens I/O or waits. A release is idempotent and must be held until
// backend cleanup actually retires the socket/scope, even after cancellation.
func (b *ConnectionBudget) Acquire(kind ConnectionKind) (func(), bool) {
	if b == nil || kind > PeerInternetConnection {
		return nil, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	limits := Internet()
	ceiling := MaxConnections
	if b.lighthouse != nil && b.lighthouse.Err() == nil {
		ceiling = LighthouseConnections
	}
	if b.total >= ceiling || kind == InternetConnection && b.internet >= limits.InternetConnections {
		return nil, false
	}
	b.total++
	if kind == InternetConnection {
		b.internet++
	}
	if kind == PeerInternetConnection {
		b.peerInternet++
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			b.total--
			if kind == InternetConnection {
				b.internet--
			}
			if kind == PeerInternetConnection {
				b.peerInternet--
			}
		})
	}, true
}

// LighthouseConnections is the handover's session-enabled lighthouse ceiling.
const LighthouseConnections = 512

// AcquireLighthouse transfers capacity to exactly one actual transport owner.
// The owner must hold it until its native scopes have joined, including shutdown.
// This changes no socket, destination, byte, WSS or request admission by itself.
func (b *ConnectionBudget) AcquireLighthouse(permission context.Context) (func(), bool) {
	if b == nil || permission == nil || permission.Err() != nil {
		return nil, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.lighthouse != nil || permission.Err() != nil {
		return nil, false
	}
	b.lighthouse = permission
	var once sync.Once
	return func() { once.Do(func() { b.mu.Lock(); b.lighthouse = nil; b.mu.Unlock() }) }, true
}

func (b *ConnectionBudget) limitLocked() int {
	if b.lighthouse != nil {
		return LighthouseConnections
	}
	return MaxConnections
}

// Limit reports the capacity still owned by the live/draining transport scope.
func (b *ConnectionBudget) Limit() int {
	if b == nil {
		return MaxConnections
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.limitLocked()
}

// Snapshot returns a synchronized value copy without identities or addresses.
func (b *ConnectionBudget) Snapshot() ConnectionCounts {
	if b == nil {
		return ConnectionCounts{}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return ConnectionCounts{Total: b.total, Internet: b.internet, PeerInternet: b.peerInternet}
}
