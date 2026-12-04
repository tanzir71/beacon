package links

import (
	"context"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func (s *peerSocketSource) personalSource() *incomingAuthorization {
	if s.ingress != nil {
		return s.ingress
	}
	return s.personal.Load()
}

// The existing record-router owner may attach one independently verified
// personal epoch to an actual public-control socket. It never replaces that
// epoch: withdrawal or a signed record replacement retires this socket before
// another authority can own private traffic. No new connection/dial is created.
func (g *lanGater) handoffPersonalSource(source *peerSocketSource) {
	if source == nil || !source.publicControl || source.callback != nil || source.ctx.Err() != nil || source.personal.Load() != nil {
		return
	}
	native := source.native.Load()
	if native == nil || !native.incoming || native.conn.IsClosed() || native.conn.RemotePeer() != native.id || !native.address.Equal(native.conn.RemoteMultiaddr()) {
		return
	}
	remote, _, valid := policy.DirectEndpoint(native.address)
	local, _, localValid := policy.DirectEndpoint(native.conn.LocalMultiaddr())
	g.mu.Lock()
	ingress := g.incoming[native.id]
	g.mu.Unlock()
	if !valid || !localValid || ingress == nil || ingress.public != native.public || !g.incomingOrdinaryAllowed(ingress, remote.Addr(), local.Addr()) || !source.personal.CompareAndSwap(nil, ingress) {
		return
	}
	stop := context.AfterFunc(ingress.ctx, source.cancel)
	context.AfterFunc(source.ctx, func() { stop() })
}

// Private work keeps the source and the original personal epoch even while
// the public role still exists. Source/record cancellation interrupts both the
// application callback and its stream; a later grant cannot rescue old work.
func (g *lanGater) privateOperation(parent context.Context, conn network.Conn) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	var dependencies []context.Context
	source := g.establishedNativeSource(conn.RemoteMultiaddr(), conn.LocalMultiaddr())
	circuit := conn.Stat().Limited
	if circuit {
		owner := g.relayClient.Load()
		if owner == nil {
			cancel()
			return ctx, cancel
		}
		session := owner.circuit(conn.RemotePeer(), conn.RemoteMultiaddr())
		if session == nil {
			cancel()
			return ctx, cancel
		}
		dependencies = append(dependencies, session.ctx)
		carrier := session.source.conn
		source = g.establishedNativeSource(carrier.RemoteMultiaddr(), carrier.LocalMultiaddr())
	}
	if source != nil {
		dependencies = append(dependencies, source.ctx)
		if ingress := source.personalSource(); ingress != nil && !circuit {
			dependencies = append(dependencies, ingress.ctx)
		}
	}
	stops := make([]func() bool, 0, len(dependencies))
	for _, dependency := range dependencies {
		stops = append(stops, context.AfterFunc(dependency, cancel))
		if dependency.Err() != nil {
			cancel()
		}
	}
	return ctx, func() {
		for _, stop := range stops {
			stop()
		}
		cancel()
	}
}
