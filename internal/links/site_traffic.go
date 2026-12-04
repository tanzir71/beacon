package links

import (
	"context"
	"sync"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/tanzir71/beacon/internal/links/policy"
)

// Multiplexed encrypted bytes cannot be attributed to individual streams at
// the raw socket. Only this exact source may spend the finite aggregate of its
// current site owners, including framing/control bytes on that connection.
type nativeSiteTraffic struct {
	mu      sync.Mutex
	owners  [policy.MaxRequests]*policy.ActiveTransfer
	changed chan struct{}
}

func (t *nativeSiteTraffic) notify() {
	if t.changed != nil {
		close(t.changed)
		t.changed = nil
	}
}

func (t *nativeSiteTraffic) take(size int) (func(int), bool, <-chan struct{}) {
	t.mu.Lock()
	defer t.mu.Unlock()
	owned := false
	for _, owner := range t.owners {
		if owner != nil {
			owned = true
			if finish, ok := owner.TakeNative(size); ok {
				return finish, true, nil
			}
		}
	}
	if t.changed == nil {
		t.changed = make(chan struct{})
	}
	return nil, owned, t.changed
}

func (t *nativeSiteTraffic) begin(ctx context.Context, budget *policy.TrafficBudget) (func(), error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	for i, value := range t.owners {
		if value != nil {
			continue
		}
		owner, ok := budget.NewSiteTransfer()
		if !ok {
			return nil, ErrBusy
		}
		t.owners[i] = owner
		t.notify()
		release := sync.OnceFunc(func() {
			t.mu.Lock()
			defer t.mu.Unlock()
			t.owners[i] = nil
			owner.Close()
			t.notify()
		})
		stop := context.AfterFunc(ctx, release)
		return func() { stop(); release() }, nil
	}
	return nil, ErrBusy
}

func (s *peerSocketSource) reserveTraffic(budget *policy.TrafficBudget, size int) (func(int), bool) {
	if finish, owned, _ := s.siteTraffic.take(size); owned {
		return finish, finish != nil
	}
	return budget.Reserve(size)
}

func (g *lanGater) beginSiteTransfer(ctx context.Context, conn network.Conn) (func(), error) {
	if ctx.Err() != nil || !g.privateConnectionAllowed(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr()) {
		return nil, ErrPeerUnavailable
	}
	if g.permits(conn.RemoteMultiaddr()) {
		return func() {}, nil // LAN has no WAN byte owner.
	}
	source := g.establishedNativeSource(conn.RemoteMultiaddr(), conn.LocalMultiaddr())
	if source == nil {
		if conn.Stat().Limited {
			return func() {}, nil // Circuit forwarding keeps its own relay budget.
		}
		return nil, ErrPeerUnavailable
	}
	native := source.native.Load()
	if source.ctx.Err() != nil || native == nil || native.id != conn.RemotePeer() || native.conn.IsClosed() {
		return nil, ErrPeerUnavailable
	}
	return source.siteTraffic.begin(ctx, g.traffic)
}
