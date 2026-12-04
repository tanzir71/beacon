package links

import (
	"context"
	"sync"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/tanzir71/beacon/internal/links/policy"
)

// Multiplexed encrypted bytes cannot be attributed to individual streams at
// the raw socket. Only this exact source may spend the finite aggregate of its
// current site/file/forwarding owners, including framing/control on that connection.
type nativeSiteTraffic struct {
	mu      sync.Mutex
	owners  [policy.MaxRequests + policy.MaxStreams]*policy.ActiveTransfer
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

func (t *nativeSiteTraffic) begin(ctx context.Context, budget *policy.TrafficBudget, fileBytes ...int64) (func(), error) {
	return t.register(ctx, func() (*policy.ActiveTransfer, bool) {
		if len(fileBytes) == 1 {
			return budget.NewFileTransfer(fileBytes[0])
		}
		if len(fileBytes) == 0 {
			return budget.NewSiteTransfer()
		}
		return nil, false
	})
}

func (t *nativeSiteTraffic) beginRelay(ctx context.Context, budget *policy.TrafficBudget, directionBytes int64) (func(), error) {
	return t.register(ctx, func() (*policy.ActiveTransfer, bool) { return budget.NewRelayTransfer(directionBytes) })
}

func (t *nativeSiteTraffic) register(ctx context.Context, newOwner func() (*policy.ActiveTransfer, bool)) (func(), error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	for i, value := range t.owners {
		if value != nil {
			continue
		}
		owner, ok := newOwner()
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

func (g *lanGater) beginSiteTransfer(ctx context.Context, conn network.Conn, fileBytes ...int64) (func(), error) {
	if len(fileBytes) > 1 || len(fileBytes) == 1 && (fileBytes[0] <= 0 || fileBytes[0] > policy.FileTransfers().ResponseBytes) {
		return nil, ErrRejected
	}
	if ctx.Err() != nil || !g.privateConnectionAllowed(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr()) {
		return nil, ErrPeerUnavailable
	}
	if conn.Stat().Limited {
		owner := g.relayClient.Load()
		if owner == nil {
			return nil, ErrPeerUnavailable
		}
		session := owner.circuit(conn.RemotePeer(), conn.RemoteMultiaddr())
		if session == nil {
			return nil, ErrPeerUnavailable
		}
		conn = session.source.conn // Fund only the independently admitted carrier.
	}
	source, err := g.transferSource(conn)
	if err != nil {
		return nil, err
	}
	if source == nil {
		return func() {}, nil
	}
	return source.siteTraffic.begin(ctx, g.traffic, fileBytes...)
}

func (g *lanGater) transferSource(conn network.Conn) (*peerSocketSource, error) {
	if g.permits(conn.RemoteMultiaddr()) {
		return nil, nil // LAN has no WAN byte owner.
	}
	source := g.establishedNativeSource(conn.RemoteMultiaddr(), conn.LocalMultiaddr())
	if source == nil {
		return nil, ErrPeerUnavailable
	}
	native := source.native.Load()
	if source.ctx.Err() != nil || native == nil || native.id != conn.RemotePeer() || native.conn.IsClosed() {
		return nil, ErrPeerUnavailable
	}
	return source, nil
}

func (g *lanGater) beginRelayTransfer(ctx context.Context, conn network.Conn, directionBytes int64) (func(), error) {
	if ctx.Err() != nil || !g.publicRelay() || !g.connectionAllowed(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr()) || !g.permitsRoute(conn.RemoteMultiaddr(), conn.LocalMultiaddr()) {
		return nil, ErrPeerUnavailable
	}
	source, err := g.transferSource(conn)
	if err != nil {
		return nil, err
	}
	if source == nil {
		return func() {}, nil
	}
	owned, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(source.ctx, cancel)
	release, err := source.siteTraffic.beginRelay(owned, g.traffic, directionBytes)
	if err != nil {
		stop()
		cancel()
		return nil, err
	}
	return func() { stop(); cancel(); release() }, nil
}
