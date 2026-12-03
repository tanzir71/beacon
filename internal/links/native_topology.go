package links

import (
	"context"
	"net/netip"
	"sync/atomic"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/transport"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/links/reach"
)

type nativeTopologyLists struct {
	authorities []*addressbook.SeedReachAuthority
}

// Published only by the existing authenticated Identify owner. Policy/byte
// checks must not take service locks or recursively ask the observer's policy.
type nativeTopologyObserver struct {
	lifetime   context.Context
	identified identifiedObservation
	remote     ma.Multiaddr
	localIP    netip.Addr
	answeredAt atomic.Int64
}

type nativeConnection struct {
	public   string
	id       peer.ID
	address  ma.Multiaddr
	conn     transport.CapableConn
	incoming bool
}

func peerFamilyEvidence(family string, onLink bool) string {
	if family == "internet" {
		return "authenticated-internet-stream"
	}
	if onLink {
		return "authenticated-lan-stream"
	}
	return "authenticated-beacon-stream"
}

// InternetConnectionCount retains physical admission/retirement accounting,
// subtracting only current authenticated domestic/provider Beacon connections.
// Reading it cannot move a socket out of the shared connection/traffic limits.
func (s *Service) InternetConnectionCount() int {
	physical := s.opts.Connections.Snapshot().PeerInternet
	s.mu.Lock()
	r := s.scope
	s.mu.Unlock()
	if r == nil || r.ctx.Err() != nil {
		return physical
	}
	for _, conn := range r.h.Network().Conns() {
		if !r.gater.permits(conn.RemoteMultiaddr()) && r.gater.connectionFamily(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr()) == "beacon" {
			physical--
		}
	}
	return max(0, physical)
}

func (g *lanGater) rememberTopologyObserver(lifetime context.Context, observed identifiedObservation) {
	local, _, valid := policy.DirectEndpoint(observed.conn.LocalMultiaddr())
	if !valid {
		return
	}
	g.topologyObserver.Store(&nativeTopologyObserver{lifetime: lifetime, identified: observed, remote: observed.conn.RemoteMultiaddr(), localIP: local.Addr()})
}

func (g *lanGater) noteTopologyAnswer(conn network.Conn, at time.Time) {
	if observer := g.topologyObserver.Load(); observer != nil && observer.identified.conn.ID() == conn.ID() {
		observer.answeredAt.Store(at.UnixNano())
	}
}

func (g *lanGater) nativeSourceIsBeacon(source *peerSocketSource) bool {
	if source == nil || source.ctx.Err() != nil {
		return false
	}
	native := source.native.Load()
	if native == nil || native.conn.IsClosed() || native.conn.RemotePeer() != native.id || !native.address.Equal(native.conn.RemoteMultiaddr()) {
		return false
	}
	if source.callback != nil {
		return g.callbackSourceIsBeacon(source)
	}
	local, _, valid := policy.DirectEndpoint(native.conn.LocalMultiaddr())
	proof, known := g.nativeBeaconProof(native.public, native.address, time.Now())
	if native.incoming {
		endpoint, _, direct := policy.DirectEndpoint(native.address)
		ingress := source.personalSource()
		if !direct || ingress == nil || ingress.ctx.Err() != nil || ingress.id != native.id || ingress.public != native.public || !ingress.ips[endpoint.Addr()] || !ingress.personal || g.incomingChoice != nil && !g.incomingChoice(native.public) {
			return false
		}
		proof, known = g.nativePeerProof(native.public, native.id, endpoint.Addr(), time.Now())
	}
	return valid && known && local.Addr() == proof.localIP
}

type nativeBeaconProof struct {
	localIP     netip.Addr
	until       time.Time
	observer    *nativeTopologyObserver
	authorities [addressbook.MaxSeedLists]*addressbook.SeedReachAuthority
	count       int
}

// Metadata can select a family and an owned source IP, but never replace the
// independent signed record/seed receipt needed for a new socket attempt.
func (g *lanGater) nativeBeaconProof(public string, address ma.Multiaddr, now time.Time) (nativeBeaconProof, bool) {
	if public == "" {
		return nativeBeaconProof{}, false
	}
	return g.nativeTopologyProof(now, func(authority *addressbook.SeedReachAuthority, observed identifiedObservation, observerAddress ma.Multiaddr, audience netip.Addr) (string, time.Time) {
		return authority.Classify(public, address, observed.source.public, observerAddress, audience, now)
	})
}

func (g *lanGater) nativeTopologyProof(now time.Time, classify func(*addressbook.SeedReachAuthority, identifiedObservation, ma.Multiaddr, netip.Addr) (string, time.Time)) (nativeBeaconProof, bool) {
	var proof nativeBeaconProof
	lists, observer := g.topologyLists.Load(), g.topologyObserver.Load()
	if lists == nil || observer == nil || observer.lifetime == nil || observer.lifetime.Err() != nil {
		return proof, false
	}
	observed := observer.identified
	if observed.source.ctx.Err() != nil || observed.conn.IsClosed() || !observer.remote.Equal(observed.conn.RemoteMultiaddr()) {
		return proof, false
	}
	observerLocal, _, observerValid := policy.DirectEndpoint(observed.conn.LocalMultiaddr())
	endpoint, _, direct := policy.DirectEndpoint(observed.address)
	if !observerValid || !direct || observerLocal.Addr() != observer.localIP {
		return proof, false
	}
	at := observed.at
	if _, protocol, _ := policy.DirectEndpoint(observer.remote); protocol == ma.P_TCP {
		if answered := time.Unix(0, observer.answeredAt.Load()); answered.After(at) {
			at = answered
		}
	}
	if at.IsZero() || now.Sub(at) >= reach.FreshFor || at.After(now.Add(5*time.Second)) {
		return proof, false
	}
	proof.localIP, proof.until, proof.observer = observer.localIP, at.Add(reach.FreshFor), observer
	var scope string
	for _, authority := range lists.authorities {
		value, expires := classify(authority, observed, observer.remote, endpoint.Addr())
		if value == "" {
			continue
		}
		if scope != "" && scope != value {
			return nativeBeaconProof{}, false
		}
		scope = value
		if proof.count == len(proof.authorities) {
			return nativeBeaconProof{}, false
		}
		proof.authorities[proof.count] = authority
		proof.count++
		if expires.Before(proof.until) {
			proof.until = expires
		}
	}
	return proof, scope == string(reach.Domestic) || scope == string(reach.OwnNetwork)
}

func (g *lanGater) nativeSourcePolicy(source *peerSocketSource) bool {
	if source.callback != nil {
		return false
	}
	if native := source.native.Load(); native != nil && g.permits(native.address) {
		return g.ordinaryLANAllowed()
	}
	if native := source.native.Load(); native != nil && native.incoming {
		remote, _, valid := policy.DirectEndpoint(native.address)
		local, _, localValid := policy.DirectEndpoint(native.conn.LocalMultiaddr())
		return valid && localValid && !native.conn.IsClosed() && g.incomingOrdinaryAllowed(source.personalSource(), remote.Addr(), local.Addr())
	}
	if g.nativeSourceIsBeacon(source) {
		return g.ordinaryLANAllowed()
	}
	return g.ordinaryWANAllowed()
}

// This lookup never grants an introduction. It applies only after a real
// secured connection has its independently admitted source attached. Incoming
// lookups must also identify the exact local socket.
func (g *lanGater) establishedNativeSource(address ma.Multiaddr, local ...ma.Multiaddr) *peerSocketSource {
	if session := g.outgoingSession(address); session != nil && session.ctx.Err() == nil {
		if source := session.source.Load(); source != nil && source.ctx.Err() == nil && source.native.Load() != nil {
			if len(local) == 0 || len(local) == 1 && source.native.Load().conn.LocalMultiaddr().Equal(local[0]) {
				return source
			}
		}
	}
	if len(local) != 1 {
		return nil // Incoming evidence must name the actual local socket as well.
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	match := func(source *peerSocketSource) bool {
		if source == nil || source.ctx.Err() != nil {
			return false
		}
		native := source.native.Load()
		return native != nil && native.address.Equal(address) && native.conn.LocalMultiaddr().Equal(local[0])
	}
	for _, accepted := range g.acceptedTCP {
		if source := accepted.source.Load(); match(source) {
			return source
		}
	}
	for _, accepted := range g.incomingQUIC {
		if match(&accepted.source) {
			return &accepted.source
		}
	}
	return nil
}
