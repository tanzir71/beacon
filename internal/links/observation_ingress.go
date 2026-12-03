package links

import (
	"context"
	"net/netip"

	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/policy"
)

type observationSource struct {
	ctx    context.Context
	id     peer.ID
	public string
	ip     netip.Addr
}

type observationCallback struct {
	observationSource
	cancel  context.CancelFunc
	address ma.Multiaddr
	localIP netip.Addr
}

// A reply allowance is scoped to one active probe and the actual introduced
// observer identity/IP. It never enters the private-contact permission map.
func (g *lanGater) observationSource(id peer.ID) *observationSource {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, session := range g.outgoing {
		if source := observationSessionSource(session, id); source != nil {
			return source
		}
	}
	return nil
}

func (g *lanGater) observationSourceAt(id peer.ID, address ma.Multiaddr) *observationSource {
	endpoint, protocol, valid := policy.DirectEndpoint(address)
	if !valid {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return observationSessionSource(g.outgoing[peerSocketKey{endpoint, protocol}], id)
}

func observationSessionSource(session *peerDialSession, id peer.ID) *observationSource {
	if session == nil || session.id != id || !session.lease.proof.Observation || !session.established.Load() || session.check() != nil {
		return nil
	}
	if source := session.source.Load(); source != nil && source.ctx.Err() == nil {
		return &observationSource{ctx: source.ctx, id: id, public: session.lease.proof.PublicKey, ip: session.key.endpoint.Addr()}
	}
	return nil
}

func (g *lanGater) callbackForIP(ip netip.Addr) *observationCallback {
	g.mu.Lock()
	defer g.mu.Unlock()
	if callback := g.observationCallback; callback != nil && callback.ctx.Err() == nil && callback.ip == ip {
		return callback
	}
	return nil
}

func (g *lanGater) observationIncoming(id peer.ID, address ma.Multiaddr) context.Context {
	endpoint, _, valid := policy.DirectEndpoint(address)
	if !valid {
		return nil
	}
	if callback := g.callbackForIP(endpoint.Addr()); callback != nil && callback.id == id && g.callbackModeAllowed(callback) {
		return callback.ctx
	}
	return nil
}

func (g *lanGater) installObservationCallback(callback *observationCallback) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if callback == nil || callback.ctx.Err() != nil || g.observationCallback != nil {
		return false
	}
	g.observationCallback = callback
	return true
}

func (g *lanGater) clearObservationCallback(callback *observationCallback) {
	g.mu.Lock()
	if g.observationCallback == callback {
		g.observationCallback = nil
	}
	g.mu.Unlock()
	callback.cancel()
}
