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
	public  string
	id      peer.ID
	address ma.Multiaddr
	conn    transport.CapableConn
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
	local, _, valid := policy.DirectEndpoint(native.conn.LocalMultiaddr())
	proof, known := g.nativeBeaconProof(native.public, native.address, time.Now())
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
	var proof nativeBeaconProof
	lists, observer := g.topologyLists.Load(), g.topologyObserver.Load()
	if public == "" || lists == nil || observer == nil || observer.lifetime == nil || observer.lifetime.Err() != nil {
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
		value, expires := authority.Classify(public, address, observed.source.public, observer.remote, endpoint.Addr(), now)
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
	if native := source.native.Load(); native != nil && g.permits(native.address) {
		return g.ordinaryLANAllowed()
	}
	if g.nativeSourceIsBeacon(source) {
		return g.ordinaryLANAllowed()
	}
	return g.ordinaryWANAllowed()
}

// This lookup never grants an introduction. It applies only after a real
// secured outgoing connection has its independently admitted source attached.
func (g *lanGater) establishedNativeSource(address ma.Multiaddr) *peerSocketSource {
	if session := g.outgoingSession(address); session != nil && session.ctx.Err() == nil {
		if source := session.source.Load(); source != nil && source.ctx.Err() == nil && source.native.Load() != nil {
			return source
		}
	}
	return nil
}
