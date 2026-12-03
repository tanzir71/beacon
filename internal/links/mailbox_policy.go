package links

import (
	"context"
	"net/netip"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func (g *lanGater) mailboxAllowed() bool     { return g.allowMailbox != nil && g.allowMailbox() }
func (g *lanGater) ordinaryLANAllowed() bool { return g.allowOutbound == nil || g.allowOutbound() }
func (g *lanGater) ordinaryWANAllowed() bool { return g.allowWAN != nil && g.allowWAN() }
func (g *lanGater) anyWANAllowed() bool      { return g.ordinaryWANAllowed() || g.mailboxAllowed() }

func (g *lanGater) ordinaryConnectionPolicy(address ma.Multiaddr, local ...ma.Multiaddr) bool {
	if g.permits(address) {
		return g.ordinaryLANAllowed()
	}
	if source := g.establishedNativeSource(address, local...); source != nil {
		return g.nativeSourcePolicy(source)
	}
	return g.ordinaryWANAllowed()
}

func restrictedRole(proof dialProvenance) bool { return proof.Mailbox || proof.Relay }

// This predicate is used only with independently authenticated record/seed
// proofs. It grants no socket authority; the exact lease is checked at I/O.
func (g *lanGater) introducedRoute(proof dialProvenance, address ma.Multiaddr) bool {
	if _, _, circuit := policy.CircuitEndpoint(address); circuit {
		owner := g.relayClient.Load()
		if owner == nil || !owner.allowed() {
			return false
		}
		source := owner.source(address, false)
		return source != nil && (g.circuitOrdinaryAllowed(proof, address, source) || g.mailboxAllowed() && proof.Mailbox && (proof.Source == dialSignedRecord || proof.Source == dialApprovedSeed))
	}
	endpoint, _, valid := policy.DirectEndpoint(address)
	if !valid {
		return false
	}
	ordinary := g.ordinaryWANAllowed() && endpoint.Addr().IsGlobalUnicast()
	if g.permits(address) {
		ordinary = g.ordinaryLANAllowed()
	} else if endpoint.Addr().IsGlobalUnicast() && (proof.Source == dialSignedRecord || proof.Source == dialApprovedSeed) {
		if _, known := g.nativeBeaconProof(proof.PublicKey, address, time.Now()); known {
			ordinary = g.ordinaryLANAllowed()
		}
	}
	if ordinary || restrictedRole(proof) && (proof.Source == dialSignedRecord || proof.Source == dialApprovedSeed) && g.mailboxAllowed() && (g.permits(address) || endpoint.Addr().IsGlobalUnicast()) {
		return true
	}
	if endpoint.Addr().IsGlobalUnicast() {
		epoch, _ := g.bootstrapAuthority(proof, address, time.Now())
		return epoch != nil
	}
	return false
}

func (g *lanGater) publicWANAllowed() bool {
	return (g.ordinaryLANAllowed() || g.ordinaryWANAllowed() || g.mailboxAllowed()) && g.publicLighthouse()
}

// Before identity is known, only a current introduced mailbox's signed IP (or
// this Run's explicit mailbox-serving permission) can admit a mailbox packet.
func (g *lanGater) mailboxIPAllowed(ip netip.Addr) bool {
	if !g.mailboxAllowed() {
		return false
	}
	if g.publicMailbox() && ip.IsGlobalUnicast() {
		return true
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, source := range g.incomingByIP[ip] {
		if (source.mailbox || source.relay) && source.ctx.Err() == nil && source.ips[ip] {
			return true
		}
	}
	return false
}

func (g *lanGater) mailboxRoute(address ma.Multiaddr) bool {
	if !g.mailboxAllowed() {
		return false
	}
	endpoint, protocol, valid := policy.DirectEndpoint(address)
	if !valid || !endpoint.Addr().IsGlobalUnicast() && !g.permits(address) {
		return false
	}
	if g.mailboxIPAllowed(endpoint.Addr()) {
		return true
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if session := g.outgoing[peerSocketKey{endpoint, protocol}]; session != nil && restrictedRole(session.lease.proof) && session.ctx.Err() == nil {
		if source := session.source.Load(); source != nil && source.ctx.Err() == nil {
			return true
		}
	}
	for _, lease := range g.authorizations {
		if restrictedRole(lease.proof) && lease.ctx.Err() == nil && (lease.approval == nil || lease.approval.Err() == nil) && (lease.expires.IsZero() || g.sourceNow().Before(lease.expires)) {
			if _, ok := lease.addresses[address.String()]; ok {
				return true
			}
		}
	}
	return false
}

func (g *lanGater) mailboxConnectionContext(id peer.ID, address ma.Multiaddr) context.Context {
	return g.restrictedContext(id, address, true)
}

// Relay infrastructure is transport authority, never a mailbox storage fact.
func (g *lanGater) restrictedConnectionContext(id peer.ID, address ma.Multiaddr) context.Context {
	return g.restrictedContext(id, address, false)
}

func (g *lanGater) restrictedContext(id peer.ID, address ma.Multiaddr, mailboxOnly bool) context.Context {
	if !g.mailboxAllowed() {
		return nil
	}
	if session := g.outgoingSession(address); session != nil && session.id == id && (session.lease.proof.Mailbox || !mailboxOnly && session.lease.proof.Relay) && session.check() == nil {
		if source := session.source.Load(); source != nil && source.ctx.Err() == nil && !g.controlOnlySource(source) {
			return source.ctx
		}
	}
	endpoint, _, valid := policy.DirectEndpoint(address)
	if !valid {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if source := g.incoming[id]; source != nil && (source.mailbox || !mailboxOnly && source.relay) && source.ctx.Err() == nil && source.ips[endpoint.Addr()] {
		return source.ctx
	}
	return nil
}

func (g *lanGater) packetSourceAllowed(source *peerSocketSource) bool {
	if source == nil || source.ctx.Err() != nil {
		return false
	}
	if source.publicControl {
		return g.nativeTransportAllowed(source)
	}
	if source.callback != nil {
		return g.callbackModeAllowed(source.callback, source.localIP)
	}
	if source.native.Load() != nil {
		return g.nativeTransportAllowed(source)
	}
	if source.pending != nil {
		return g.nativeDialCurrent(source.pending)
	}
	if source.bootstrap != nil {
		return source.bootstrap.ctx.Err() == nil && source.bootstrap.epoch.Err() == nil && (g.ordinaryLANAllowed() || g.mailboxAllowed() || g.ordinaryWANAllowed())
	}
	if source.ingress != nil {
		return g.incomingOrdinaryAllowed(source.ingress, source.remoteIP, source.localIP) || source.restricted && g.mailboxAllowed()
	}
	return g.ordinaryWANAllowed() || source.restricted && g.mailboxAllowed()
}

func (g *lanGater) mailboxLANPacket(endpoint netip.AddrPort) bool {
	if !g.mailboxAllowed() {
		return false
	}
	if g.mailboxIPAllowed(endpoint.Addr()) {
		return true
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	session := g.outgoing[peerSocketKey{endpoint, ma.P_QUIC_V1}]
	return session != nil && restrictedRole(session.lease.proof) && session.ctx.Err() == nil && session.source.Load() != nil && session.source.Load().ctx.Err() == nil
}
