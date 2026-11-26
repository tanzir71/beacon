package events

import (
	"time"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/links/policy"
)

// Only the verified ordinary-message worker marks an automatic original offer.
// Explicit publications and all receipt/terminal replays always send afresh.
type internetOriginalOfferKey struct{}

func (a *internetSession) pruneOriginalAcceptances(now time.Time) {
	for id, until := range a.acceptedOriginals {
		if !now.Before(until) {
			delete(a.acceptedOriginals, id)
		}
	}
}

func (a *internetSession) recentOriginalAcceptance(id nostr.ID, now time.Time) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pruneOriginalAcceptances(now)
	until, exists := a.acceptedOriginals[id]
	return exists && now.Before(until)
}

func (a *internetSession) rememberOriginalAcceptance(id nostr.ID, now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pruneOriginalAcceptances(now)
	if len(a.acceptedOriginals) >= MaxQueued {
		return
	}
	if a.acceptedOriginals == nil {
		a.acceptedOriginals = make(map[nostr.ID]time.Time)
	}
	a.acceptedOriginals[id] = now.Add(time.Duration(policy.Internet().TrafficWindowSeconds) * time.Second)
}
