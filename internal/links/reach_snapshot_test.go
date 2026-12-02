package links

import (
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/tanzir71/beacon/internal/links/reach"
)

func TestReachRequiresFreshBeaconAnswersNotTransportOrAddresses(t *testing.T) {
	a, b := loopbackService(t, "tcp", nil), loopbackService(t, "tcp", nil)
	stop, _ := startTestService(t, a)
	startTestService(t, b)
	if got := a.ReachSnapshot(); got.State != reach.OffGrid || !got.Coverage.LAN {
		t.Fatal("empty live scope", got)
	}
	info, err := peer.AddrInfoFromString(b.Addresses()[0])
	if err != nil {
		t.Fatal(err)
	}
	revoke, err := a.scope.gater.authorize(t.Context(), *info, dialExplicit, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.scope.h.Connect(t.Context(), *info); err != nil {
		revoke()
		t.Fatal(err)
	}
	revoke()
	if got := a.ReachSnapshot(); got.State != reach.OffGrid || len(got.Evidence) != 0 {
		t.Fatal("transport alone became reach evidence", got)
	}
	introduceTestPeer(t, a, b)
	if got := a.ReachSnapshot(); got.State != reach.LAN || len(got.Evidence) != 1 || got.Evidence[0].Target != b.opts.Identity.NostrPublicKey().Hex() {
		t.Fatal("authenticated answer missing", got)
	}
	a.scope.mu.Lock()
	for key, value := range a.scope.peers {
		value.LastSeen = time.Now().Add(-reach.FreshFor)
		a.scope.peers[key] = value
	}
	for key, value := range a.scope.observed {
		value.LastSeen = time.Now().Add(-reach.FreshFor)
		a.scope.observed[key] = value
	}
	a.scope.mu.Unlock()
	if len(a.Peers()) != 1 {
		t.Fatal("reach expiry changed the existing peer snapshot lifetime")
	}
	if got := a.ReachSnapshot(); got.State != reach.OffGrid || len(got.Evidence) != 0 {
		t.Fatal("stale answer survived", got)
	}
	stop()
	deadline := time.Now().Add(5 * time.Second)
	for a.Ready() {
		if time.Now().After(deadline) {
			t.Fatal("scope did not stop")
		}
		time.Sleep(time.Millisecond)
	}
	if got := a.ReachSnapshot(); got.State != reach.Unknown || got.Coverage.LAN {
		t.Fatal("stopped scope retained measured reach", got)
	}
}
