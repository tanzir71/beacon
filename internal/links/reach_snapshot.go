package links

import (
	"time"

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
	for _, peer := range peers {
		observations = append(observations, reach.Observation{Target: peer.NostrPublicKey, Source: reach.Contact, Scope: reach.ScopeLAN, Transport: reach.LANStream, Answered: true, At: peer.LastSeen})
	}
	return reach.Infer(now, reach.Coverage{LAN: true}, observations)
}
