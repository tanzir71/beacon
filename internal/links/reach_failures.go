package links

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"time"

	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/links/reach"
)

// At most eight addresses for each of the 8 x 32 introduced lighthouse entries.
// This is per-Run observation storage, never another dial/retry allowance.
const maxReachFailures = addressbook.MaxSeedLists * addressbook.MaxSeedEntries * maxAddresses

type reachDialAttempt struct {
	networkIO    atomic.Bool
	localShaping atomic.Bool
}

type reachFailureKey struct{ public, address string }
type reachFailure struct {
	authority *addressbook.DialObservationAuthority
	proof     dialProvenance
	address   ma.Multiaddr
	at        time.Time
}

func reachNetworkFailure(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	var networkError net.Error
	return errors.As(err, &networkError) && networkError.Timeout() || reachNetworkErrno(err)
}

func (s *peerDialSession) recordReachFailure(err error, tcpConnect bool) {
	// A per-address SDK timeout may finish a real attempt while its original
	// introduction remains alive. User/owner cancellation or expiry of that
	// introduction cannot become a negative network observation.
	if !reachNetworkFailure(err) || s.lease.ctx.Err() != nil || s.check() != nil {
		return
	}
	_, protocol, direct := policy.DirectEndpoint(s.address)
	if !direct || tcpConnect && protocol != ma.P_TCP || !tcpConnect && (protocol != ma.P_QUIC_V1 || !s.attempt.networkIO.Load() || s.attempt.localShaping.Load()) {
		return
	}
	source := s.source.Load()
	if source == nil || source.ctx.Err() != nil {
		return
	}
	authority := addressbook.DialObservationSource(source.ctx)
	now := time.Now()
	public, address, _ := authority.Observation(now)
	if public == "" || public != s.lease.proof.PublicKey || address != s.address.String() {
		return
	}
	key := reachFailureKey{public, address}
	s.g.mu.Lock()
	defer s.g.mu.Unlock()
	s.g.pruneReachFailuresLocked(now)
	if s.g.reachFailures == nil {
		s.g.reachFailures = make(map[reachFailureKey]reachFailure)
	}
	if _, exists := s.g.reachFailures[key]; !exists && len(s.g.reachFailures) >= maxReachFailures {
		return // Missing evidence cannot justify a filtered label.
	}
	s.g.reachFailures[key] = reachFailure{authority, s.lease.proof, s.address, now}
}

func (g *lanGater) pruneReachFailuresLocked(now time.Time) {
	for key, failure := range g.reachFailures {
		public, address, _ := failure.authority.Observation(now)
		if public != key.public || address != key.address || now.Sub(failure.at) >= reach.FreshFor || failure.at.After(now.Add(5*time.Second)) {
			delete(g.reachFailures, key)
		}
	}
}

func (g *lanGater) reachFailureSnapshot(now time.Time) []reachFailure {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.pruneReachFailuresLocked(now)
	result := make([]reachFailure, 0, len(g.reachFailures))
	for _, failure := range g.reachFailures {
		result = append(result, failure)
	}
	return result
}
