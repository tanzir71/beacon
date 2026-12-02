package links

import (
	"context"
	"net"
	"net/netip"

	"github.com/libp2p/go-libp2p/core/transport"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/policy"
)

type incomingPeerQUIC struct {
	source peerSocketSource
	key    peerSocketKey
	g      *lanGater
}

func (s *incomingPeerQUIC) release() {
	s.source.cancel()
	s.g.mu.Lock()
	if s.g.incomingQUIC[s.key] == s {
		delete(s.g.incomingQUIC, s.key)
	}
	s.g.mu.Unlock()
}

type peerQUICListener struct {
	transport.Listener
	g *lanGater
}

func (l *peerQUICListener) Accept() (transport.CapableConn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil || l.g.permits(conn.RemoteMultiaddr()) {
			return conn, err
		}
		allowed := l.g.incomingConnectionContext(conn.RemotePeer(), conn.RemoteMultiaddr())
		if allowed == nil {
			_ = conn.Close()
			continue
		}
		endpoint, _, valid := policy.DirectEndpoint(conn.RemoteMultiaddr())
		if !valid {
			_ = conn.Close()
			continue
		}
		owned, cancel := context.WithCancel(allowed)
		session := &incomingPeerQUIC{source: peerSocketSource{ctx: owned, cancel: cancel, restricted: l.g.restrictedConnectionContext(conn.RemotePeer(), conn.RemoteMultiaddr()) != nil || l.g.publicMailbox()}, key: peerSocketKey{endpoint, ma.P_QUIC_V1}, g: l.g}
		l.g.mu.Lock()
		if l.g.incomingQUIC == nil {
			l.g.incomingQUIC = make(map[peerSocketKey]*incomingPeerQUIC)
		}
		if l.g.incomingQUIC[session.key] != nil || len(l.g.incomingQUIC) >= l.g.connectionCapacity() {
			l.g.mu.Unlock()
			cancel()
			_ = conn.Close()
			continue
		}
		l.g.incomingQUIC[session.key] = session
		l.g.mu.Unlock()
		bound, err := bindSourceConnection(owned, conn, cancel, session.release)
		if err == nil {
			return bound, nil
		}
	}
}

func (g *lanGater) quicPacketSource(address *net.UDPAddr, write bool) (*peerSocketSource, bool) {
	if address == nil || address.Port <= 0 || address.Port > 65535 || address.Zone != "" {
		return nil, false
	}
	endpoint := address.AddrPort()
	if endpoint.Addr().Is4In6() {
		endpoint = netip.AddrPortFrom(endpoint.Addr().Unmap(), endpoint.Port())
	}
	if !endpoint.Addr().IsGlobalUnicast() || !g.anyWANAllowed() {
		return nil, false
	}
	key := peerSocketKey{endpoint, ma.P_QUIC_V1}
	g.mu.Lock()
	outgoing, incoming := g.outgoing[key], g.incomingQUIC[key]
	g.mu.Unlock()
	if outgoing != nil {
		if outgoing.check() != nil {
			return nil, false
		}
		if write {
			source, err := outgoing.authorize(outgoing.dialCtx)
			return source, err == nil
		}
		source := outgoing.source.Load()
		return source, source != nil && source.ctx.Err() == nil
	}
	if incoming != nil {
		return &incoming.source, g.packetSourceAllowed(&incoming.source)
	}
	if g.publicWANAllowed() {
		return &peerSocketSource{ctx: g.publicContext, restricted: g.publicMailbox()}, true
	}
	if callback := g.callbackForIP(endpoint.Addr()); callback != nil {
		return &peerSocketSource{ctx: callback.ctx}, true
	}
	// Before TLS identifies the peer, only an explicitly permitted signed IP
	// can elicit a packet. Identity is checked again by the secured gater.
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, source := range g.incomingByIP[endpoint.Addr()] {
		if source.ctx.Err() == nil && (g.ordinaryWANAllowed() || (source.mailbox || source.relay) && g.mailboxAllowed()) {
			return &peerSocketSource{ctx: source.ctx, restricted: source.mailbox || source.relay}, true
		}
	}
	return nil, false
}
