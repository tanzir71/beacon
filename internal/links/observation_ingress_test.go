package links

import (
	"context"
	"net/netip"
	"testing"

	ma "github.com/multiformats/go-multiaddr"
)

func TestObservationCallbackIsExactRevocableAndNeverPersonalPermission(t *testing.T) {
	allowed := true
	g := &lanGater{allowWAN: func() bool { return allowed }}
	observer, other := testIdentity(t), testIdentity(t)
	ip := netip.MustParseAddr("198.18.0.1")
	address := ma.StringCast("/ip4/198.18.0.1/udp/4001/quic-v1")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	callback := &observationCallback{observationSource: observationSource{ctx: ctx, id: observer.PeerID(), ip: ip}, cancel: cancel}
	if !g.installObservationCallback(callback) || g.installObservationCallback(callback) {
		t.Fatal("callback allowance was missing or admitted overlapping work")
	}
	if !g.incomingIP(ip) || g.observationIncoming(observer.PeerID(), address) != ctx {
		t.Fatal("exact live callback was refused")
	}
	if g.observationIncoming(other.PeerID(), address) != nil || g.incomingIP(netip.MustParseAddr("198.18.0.2")) || g.observationIncoming(observer.PeerID(), ma.StringCast("/ip4/198.18.0.2/tcp/4001")) != nil {
		t.Fatal("callback allowance escaped its authenticated observer and IP")
	}
	if g.incomingPeer(observer.PeerID(), address) != nil || len(g.incoming) != 0 || len(g.incomingByIP) != 0 {
		t.Fatal("callback allowance created personal-message authority")
	}
	allowed = false
	if g.incomingIP(ip) || g.observationIncoming(observer.PeerID(), address) != nil {
		t.Fatal("callback bypassed paused WAN policy")
	}
	allowed = true
	g.clearObservationCallback(callback)
	if ctx.Err() == nil || g.incomingIP(ip) || g.observationIncoming(observer.PeerID(), address) != nil || g.installObservationCallback(callback) {
		t.Fatal("retired callback allowance remained usable")
	}
}

func TestObservationUsesTheActualConnectionSourceAmongMultipleServerAddresses(t *testing.T) {
	observer, other := testIdentity(t), testIdentity(t)
	g := &lanGater{allowWAN: func() bool { return true }, outgoing: make(map[peerSocketKey]*peerDialSession)}
	contexts := make([]context.Context, 2)
	cancels := make([]context.CancelFunc, 2)
	addresses := []ma.Multiaddr{ma.StringCast("/ip4/198.18.0.1/tcp/4001"), ma.StringCast("/ip4/198.18.0.2/tcp/4001")}
	for index, ip := range []string{"198.18.0.1", "198.18.0.2"} {
		contexts[index], cancels[index] = context.WithCancel(t.Context())
		t.Cleanup(cancels[index])
		key := peerSocketKey{netip.MustParseAddrPort(ip + ":4001"), ma.P_TCP}
		session := &peerDialSession{g: g, id: observer.PeerID(), key: key, ctx: contexts[index], lease: &dialAuthorization{proof: dialProvenance{Observation: true}}}
		session.established.Store(true)
		session.source.Store(&peerSocketSource{ctx: contexts[index]})
		g.outgoing[key] = session
	}
	for index, address := range addresses {
		if source := g.observationSourceAt(observer.PeerID(), address); source == nil || source.ctx != contexts[index] {
			t.Fatal("observation borrowed another connection's authority", index, source)
		}
	}
	if g.observationSourceAt(other.PeerID(), addresses[0]) != nil || g.observationSourceAt(observer.PeerID(), ma.StringCast("/ip4/198.18.0.1/tcp/4002")) != nil {
		t.Fatal("observation borrowed an identity or endpoint")
	}
	cancels[0]()
	if g.observationSourceAt(observer.PeerID(), addresses[0]) != nil || g.observationSourceAt(observer.PeerID(), addresses[1]) == nil {
		t.Fatal("source revocation crossed independent server connections")
	}
}
