package links

import (
	"context"
	"net/netip"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/transport"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func (g *lanGater) incomingSocketSource(ctx context.Context, cancel context.CancelFunc, conn transport.CapableConn) *peerSocketSource {
	source := &peerSocketSource{}
	g.initializeIncomingSource(source, ctx, cancel, conn)
	return source
}

func (g *lanGater) initializeIncomingSource(source *peerSocketSource, ctx context.Context, cancel context.CancelFunc, conn transport.CapableConn) {
	source.ctx, source.cancel = ctx, cancel
	source.restricted = g.restrictedConnectionContext(conn.RemotePeer(), conn.RemoteMultiaddr()) != nil || g.publicMailbox()
	remote, _, remoteValid := policy.DirectEndpoint(conn.RemoteMultiaddr())
	local, _, localValid := policy.DirectEndpoint(conn.LocalMultiaddr())
	if remoteValid && localValid {
		source.remoteIP, source.localIP = remote.Addr(), local.Addr()
		if callback := g.callbackForIP(remote.Addr()); callback != nil && callback.id == conn.RemotePeer() && g.callbackModeAllowed(callback, local.Addr()) {
			source.callback = callback
			source.native.Store(&nativeConnection{public: callback.public, id: conn.RemotePeer(), address: conn.RemoteMultiaddr(), conn: conn, incoming: true})
			return
		}
	}
	if ingress := g.incomingPeer(conn.RemotePeer(), conn.RemoteMultiaddr()); ingress != nil {
		source.ingress = ingress
		source.native.Store(&nativeConnection{public: ingress.public, id: conn.RemotePeer(), address: conn.RemoteMultiaddr(), conn: conn, incoming: true})
	} else if g.publicWANAllowed() {
		source.publicControl = true
		public, _ := transportNostrKey(conn.RemotePublicKey())
		source.native.Store(&nativeConnection{public: public, id: conn.RemotePeer(), address: conn.RemoteMultiaddr(), conn: conn, incoming: true})
	}
}

func (g *lanGater) nativePeerProof(public string, id peer.ID, ip netip.Addr, now time.Time) (nativeBeaconProof, bool) {
	if public == "" || id == "" || !ip.IsValid() {
		return nativeBeaconProof{}, false
	}
	return g.nativeTopologyProof(now, func(authority *addressbook.SeedReachAuthority, observed identifiedObservation, observerAddress ma.Multiaddr, audience netip.Addr) (string, time.Time) {
		return authority.ClassifyPeerIP(public, id.String(), ip, observed.source.public, observerAddress, audience, now)
	})
}

func (g *lanGater) incomingOrdinaryAllowed(source *incomingAuthorization, ip netip.Addr, local ...netip.Addr) bool {
	if source == nil || !source.personal || !source.ips[ip] || source.ctx != nil && source.ctx.Err() != nil {
		return false
	}
	if g.incomingChoice != nil && !g.incomingChoice(source.public) {
		return false
	}
	if proof, known := g.nativePeerProof(source.public, source.id, ip, time.Now()); known {
		return g.ordinaryLANAllowed() && (len(local) == 0 || len(local) == 1 && local[0] == proof.localIP)
	}
	return g.ordinaryWANAllowed()
}

func (g *lanGater) incomingLocalAllowed(id peer.ID, remote, local ma.Multiaddr) bool {
	endpoint, _, valid := policy.DirectEndpoint(remote)
	localEndpoint, _, localValid := policy.DirectEndpoint(local)
	if !valid || !localValid {
		return false
	}
	if callback := g.callbackForIP(endpoint.Addr()); callback != nil && callback.id == id && g.observationIncoming(id, remote) != nil {
		return g.callbackModeAllowed(callback, localEndpoint.Addr())
	}
	if source := g.incomingPeer(id, remote); source != nil {
		return g.incomingOrdinaryAllowed(source, endpoint.Addr(), localEndpoint.Addr()) || (source.mailbox || source.relay) && g.mailboxAllowed()
	}
	return g.ordinaryWANAllowed() || g.publicWANAllowed()
}

func (g *lanGater) incomingIPOn(ip, localIP netip.Addr) bool {
	if callback := g.callbackForIP(ip); callback != nil && g.callbackModeAllowed(callback, localIP) {
		return true
	}
	if g.ordinaryWANAllowed() || g.publicWANAllowed() || g.mailboxIPAllowed(ip) {
		return g.incomingIP(ip)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, source := range g.incomingByIP[ip] {
		if g.incomingOrdinaryAllowed(source, ip, localIP) {
			return true
		}
	}
	return false
}
