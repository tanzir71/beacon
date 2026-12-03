package links

import (
	"net/netip"
	"time"

	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func (g *lanGater) relayBeaconPath(source *relaySource) bool {
	return source != nil && !source.conn.IsClosed() && source.ctx.Err() == nil && g.connectionFamily(source.conn.RemotePeer(), source.conn.RemoteMultiaddr(), source.conn.LocalMultiaddr()) == "beacon"
}

func (g *lanGater) circuitBeaconProof(proof dialProvenance, address ma.Multiaddr, source *relaySource) bool {
	if proof.PublicKey == "" || proof.PeerID == "" || !g.relayBeaconPath(source) {
		return false
	}
	now := time.Now()
	topology, known := g.nativeTopologyProof(now, func(authority *addressbook.SeedReachAuthority, observed identifiedObservation, observerAddress ma.Multiaddr, audience netip.Addr) (string, time.Time) {
		return authority.ClassifyCircuit(proof.PublicKey, proof.PeerID, address, observed.source.public, observerAddress, audience, now)
	})
	if !known {
		return false
	}
	if g.permits(source.conn.RemoteMultiaddr()) {
		return true
	}
	local, _, valid := policy.DirectEndpoint(source.conn.LocalMultiaddr())
	return valid && local.Addr() == topology.localIP
}

func (g *lanGater) circuitOrdinaryAllowed(proof dialProvenance, address ma.Multiaddr, source *relaySource) bool {
	if g.circuitBeaconProof(proof, address, source) {
		return g.ordinaryLANAllowed()
	}
	return g.ordinaryWANAllowed()
}

func (s *circuitSession) beaconPath() bool {
	return s.secured.Load() && s.owner.r.gater.circuitBeaconProof(s.proof, s.topologyAddress, s.source)
}

func (s *circuitSession) ordinaryAllowed() bool {
	return s.owner.r.gater.circuitOrdinaryAllowed(s.proof, s.topologyAddress, s.source)
}

// An incoming socket can use an ephemeral relay port. Scope comes only from the
// destination's current signed canonical route through this independently
// admitted relay, then that exact route's approved destination metadata.
func (s *circuitSession) incomingTopology(incoming *incomingAuthorization) ma.Multiaddr {
	canonical := s.source.address.Encapsulate(ma.StringCast("/p2p/" + s.source.conn.RemotePeer().String() + "/p2p-circuit"))
	for _, address := range incoming.circuits {
		if address.Equal(canonical) {
			return address
		}
	}
	return nil
}
