package links

import (
	"time"

	ma "github.com/multiformats/go-multiaddr"

	"github.com/tanzir71/beacon/internal/links/reach"
)

// ReachSnapshot captures the live scope and authenticated Beacon answers under
// one lifecycle lock. Addresses, legacy announcements and bare transport
// connections cannot create reach evidence. Reading it performs no dial.
func (s *Service) ReachSnapshot() reach.Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if s.scope == nil || s.scope.ctx.Err() != nil {
		return reach.Infer(now, reach.Coverage{}, nil)
	}
	peers := s.peersLocked(now)
	observations := make([]reach.Observation, 0, len(peers))
	coverage := reach.Coverage{LAN: true, Contacts: s.opts.AllowWAN != nil}
	for _, peer := range peers {
		scope, transport := reach.ScopeLAN, reach.LANStream
		if peer.Family == "internet" {
			scope, transport = "", reach.TCP
			if len(peer.Addresses) > 0 {
				if address, err := ma.NewMultiaddr(peer.Addresses[0]); err == nil {
					if _, err := address.ValueForProtocol(ma.P_QUIC_V1); err == nil {
						transport = reach.QUIC
					}
				}
			}
		}
		observations = append(observations, reach.Observation{Target: peer.NostrPublicKey, Source: reach.Contact, Scope: scope, Transport: transport, Answered: true, At: peer.LastSeen})
	}
	return reach.Infer(now, coverage, observations)
}
