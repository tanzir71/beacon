package events

import (
	"sync"

	"fiatjaf.com/nostr"
)

// Keep immutable positive SDK facts across this Service's Runs. The bound fits
// a full message store plus the three ordinary pending queues; eviction only
// causes another SDK check. No plaintext, persisted trust or acceptance policy
// is cached. Record authentication and packet/binding checks still run afresh.
const maximumSignatureFacts = MaxMessages + 3*MaxQueued

type signatureFact struct {
	id        nostr.ID
	publicKey nostr.PubKey
	signature [64]byte
}

type signatureFacts struct {
	mu      sync.Mutex
	entries map[signatureFact]struct{}
	order   []signatureFact
	next    int
	limit   int // zero uses the fixed production bound; smaller test instances are internal.
}

func (facts *signatureFacts) verify(event nostr.Event, check func(nostr.Event) bool) bool {
	// VerifySignature also recomputes the ID. Never key a fact using a packet's
	// untrusted claimed ID, which could otherwise survive a body mutation.
	key := signatureFact{id: event.GetID(), publicKey: event.PubKey, signature: event.Sig}
	facts.mu.Lock()
	_, exists := facts.entries[key]
	facts.mu.Unlock()
	if exists {
		return true
	}
	// Native SDK work stays outside the cache lock. Concurrent misses may each
	// verify, but do not queue or let one caller publish an unverified result.
	if !check(event) {
		return false
	}
	facts.mu.Lock()
	defer facts.mu.Unlock()
	if _, exists := facts.entries[key]; exists {
		return true
	}
	if facts.entries == nil {
		facts.entries = make(map[signatureFact]struct{})
	}
	limit := facts.limit
	if limit <= 0 || limit > maximumSignatureFacts {
		limit = maximumSignatureFacts
	}
	if len(facts.order) < limit {
		facts.order = append(facts.order, key)
	} else {
		delete(facts.entries, facts.order[facts.next])
		facts.order[facts.next] = key
		facts.next = (facts.next + 1) % limit
	}
	facts.entries[key] = struct{}{}
	return true
}

func (s *Service) verifySignature(event nostr.Event) bool {
	if s.host != nil {
		return s.host.verifySignature(event)
	}
	return s.signatures.verify(event, startupSignature)
}
