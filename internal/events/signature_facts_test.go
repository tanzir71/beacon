package events

import (
	"sync"
	"sync/atomic"
	"testing"

	"fiatjaf.com/nostr"
)

func signedFactEvent(t *testing.T, content string) nostr.Event {
	t.Helper()
	event := nostr.Event{Kind: 1, CreatedAt: 1, Tags: nostr.Tags{{"p", "recipient"}}, Content: content}
	if err := newIdentity(t).Signer().SignEvent(t.Context(), &event); err != nil {
		t.Fatal(err)
	}
	return event
}

func TestSignatureFactsRequireSDKSuccessAndBindRecomputedBodyKeyAndSignature(t *testing.T) {
	event := signedFactEvent(t, "authenticated signature fact")
	facts := signatureFacts{}
	calls := 0
	verify := func(value nostr.Event) bool { calls++; return startupSignature(value) }
	first, second := facts.verify(event, verify), facts.verify(event, verify)
	if !first || !second || calls != 1 {
		t.Fatal("exact known fact did not reuse a successful SDK check", calls)
	}
	for _, mutation := range []string{"content", "tags", "kind", "created", "public-key", "signature"} {
		t.Run(mutation, func(t *testing.T) {
			changed := event
			switch mutation {
			case "content":
				changed.Content += " changed"
			case "tags":
				changed.Tags = nostr.Tags{{"p", "someone else"}}
			case "kind":
				changed.Kind++
			case "created":
				changed.CreatedAt++
			case "public-key":
				changed.PubKey = newIdentity(t).NostrPublicKey()
			case "signature":
				changed.Sig[0] ^= 1
			}
			// Deliberately retain the known event's claimed ID. The cache must
			// recompute it through the SDK instead of trusting that column.
			before := calls
			first, second := facts.verify(changed, verify), facts.verify(changed, verify)
			if first || second || calls != before+2 {
				t.Fatal("changed or invalid packet reused a positive fact", calls-before)
			}
		})
	}
	if len(facts.entries) != 1 {
		t.Fatal("invalid signatures occupied cache capacity", len(facts.entries))
	}
}

func TestSignatureFactsEvictWithinBoundAndReverifyEvictedPackets(t *testing.T) {
	facts := signatureFacts{limit: 2}
	events := []nostr.Event{signedFactEvent(t, "one"), signedFactEvent(t, "two"), signedFactEvent(t, "three")}
	calls := 0
	verify := func(value nostr.Event) bool { calls++; return startupSignature(value) }
	for _, event := range events {
		if !facts.verify(event, verify) {
			t.Fatal("genuine SDK signature refused")
		}
	}
	if calls != 3 || len(facts.entries) != 2 || len(facts.order) != 2 {
		t.Fatal("signature cache exceeded its bound", calls, len(facts.entries), len(facts.order))
	}
	if !facts.verify(events[0], verify) || calls != 4 || len(facts.entries) != 2 {
		t.Fatal("evicted packet bypassed the SDK", calls, len(facts.entries))
	}
}

func TestSignatureFactsConcurrentChecksStayBounded(t *testing.T) {
	event := signedFactEvent(t, "concurrent exact signature")
	facts := signatureFacts{limit: 2}
	var calls atomic.Int32
	verify := func(value nostr.Event) bool { calls.Add(1); return startupSignature(value) }
	var workers sync.WaitGroup
	for range 8 {
		workers.Go(func() {
			for range 8 {
				if !facts.verify(event, verify) {
					t.Error("genuine concurrent signature refused")
				}
			}
		})
	}
	workers.Wait()
	if calls.Load() < 1 || calls.Load() > 8 || len(facts.entries) != 1 || len(facts.order) != 1 {
		t.Fatal("concurrent miss escaped the bounded cache", calls.Load(), len(facts.entries), len(facts.order))
	}
	before := calls.Load()
	if !facts.verify(event, verify) || calls.Load() != before {
		t.Fatal("joined successful fact was lost")
	}
}
