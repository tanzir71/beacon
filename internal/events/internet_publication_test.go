package events

import (
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestInternetOriginalAcceptanceExpiresWithoutExtendingOnLogicalRetry(t *testing.T) {
	a := &internetSession{}
	id := nostr.ID{1}
	now := time.Now()
	a.rememberOriginalAcceptance(id, now)
	window := time.Duration(policy.Internet().TrafficWindowSeconds) * time.Second
	if !a.recentOriginalAcceptance(id, now.Add(window-time.Millisecond)) {
		t.Fatal("recent exact acceptance was lost")
	}
	if a.recentOriginalAcceptance(id, now.Add(window)) {
		t.Fatal("logical retries extended acknowledgement pacing forever")
	}
	if len(a.acceptedOriginals) != 0 {
		t.Fatal("expired metadata retained")
	}
	if (&internetSession{}).recentOriginalAcceptance(id, now) {
		t.Fatal("acceptance leaked into another Run/source")
	}
	for index := range MaxQueued + 1 {
		a.rememberOriginalAcceptance(nostr.ID{byte(index), byte(index >> 8)}, now)
	}
	if len(a.acceptedOriginals) != MaxQueued {
		t.Fatal("original acknowledgement metadata exceeded existing queue bound", len(a.acceptedOriginals))
	}
	if a.recentOriginalAcceptance(nostr.ID{0, 1}, now) {
		t.Fatal("cache overflow evicted a live acknowledged original")
	}
}
