package links

import (
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestPeerExchangeQuotaSurvivesReconnectAndBoundsBothDirections(t *testing.T) {
	limits := policy.Exchange()
	id := testIdentity(t).PeerID()
	var budget exchangeBudget
	now := time.Now()
	for i := 0; i < limits.RequestsPerPeer; i++ {
		if !budget.request(id, now) {
			t.Fatal("premature request refusal", i)
		}
	}
	if budget.request(id, now.Add(time.Second)) {
		t.Fatal("reconnected peer reset request quota")
	}
	if !budget.spend(id, now, true, limits.BytesPerPeer, limits.RecordsPerPeer) {
		t.Fatal("bounded inbound transfer refused")
	}
	if budget.spend(id, now, true, 1, 0) || budget.spend(id, now, true, 0, 1) {
		t.Fatal("inbound quota exceeded")
	}
	if !budget.spend(id, now, false, limits.BytesPerPeer, limits.RecordsPerPeer) {
		t.Fatal("inbound spent the independent outbound allowance")
	}
	if budget.spend(id, now, false, 1, 0) || budget.spend(id, now, false, 0, 1) {
		t.Fatal("outbound quota exceeded")
	}
	if budget.spend(id, now, true, -1, 0) || budget.spend(id, now, true, 0, -1) {
		t.Fatal("negative input replenished quota")
	}
	if budget.request(id, now.Add(-time.Second)) {
		t.Fatal("clock rollback replenished quota")
	}
	if !budget.request(id, now.Add(time.Minute)) {
		t.Fatal("quota did not resume after window")
	}
	if !budget.spend(id, now.Add(time.Minute), true, 1, 1) {
		t.Fatal("new window retained old byte/record use")
	}
}

func TestPeerExchangeGlobalQuotaBoundsIdentityChurn(t *testing.T) {
	var budget exchangeBudget
	limits := policy.Exchange()
	now := time.Now()
	for i := 0; i < limits.RequestsGlobal; i++ {
		if !budget.request(testIdentity(t).PeerID(), now) {
			t.Fatal("premature global refusal", i)
		}
	}
	if budget.request(testIdentity(t).PeerID(), now) {
		t.Fatal("identity churn bypassed global request quota")
	}
	if len(budget.peers) > maxPeers {
		t.Fatal("unbounded quota ledger")
	}
}
