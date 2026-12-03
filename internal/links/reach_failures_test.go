package links

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestReachFailureRefusesLocalShapingCancellationAndMissingIO(t *testing.T) {
	_, book := recordTestService(t, "tcp")
	b := loopbackService(t, "tcp", nil)
	address := ma.StringCast(fmt.Sprintf("/ip4/%s/udp/20002/quic-v1", localOffLinkIPv4(t)))
	route, review := approvedSeedRoute(t, book, b, []string{address.String() + "/p2p/" + b.opts.Identity.PeerID().String()})
	receipt, err := book.ReserveSeedDial(t.Context(), route, time.Now())
	if err != nil || !receipt.Granted() {
		t.Fatal("source reservation", err)
	}
	var allowed atomic.Bool
	allowed.Store(true)
	g := &lanGater{lifetime: t.Context(), allowWAN: allowed.Load, traffic: policy.NewTrafficBudget()}
	info := peer.AddrInfo{ID: b.opts.Identity.PeerID(), Addrs: []ma.Multiaddr{address}}
	revoke, err := g.authorize(t.Context(), info, dialApprovedSeed, nil, receipt)
	if err != nil {
		t.Fatal(err)
	}
	defer revoke()
	lease, err := g.authorization(info.ID, address)
	if err != nil {
		t.Fatal(err)
	}
	session, err := g.registerPeerDial(t.Context(), info.ID, address, lease)
	if err != nil {
		t.Fatal(err)
	}
	defer session.release()
	if _, err := session.authorize(t.Context()); err != nil {
		t.Fatal(err)
	}
	session.recordReachFailure(context.DeadlineExceeded, false) // No native packet.
	session.attempt.networkIO.Store(true)
	session.attempt.localShaping.Store(true)
	session.recordReachFailure(context.DeadlineExceeded, false)
	session.attempt.localShaping.Store(false)
	session.recordReachFailure(context.Canceled, false)
	session.recordReachFailure(ErrBusy, false)
	allowed.Store(false)
	session.recordReachFailure(context.DeadlineExceeded, false)
	if got := g.reachFailureSnapshot(time.Now()); len(got) != 0 {
		t.Fatal("local condition became a network failure", got)
	}
	allowed.Store(true)
	session.recordReachFailure(context.DeadlineExceeded, false)
	before := g.reachFailureSnapshot(time.Now())
	if len(before) != 1 {
		t.Fatal("admitted network outcome missing", before)
	}
	session.release()
	if after := g.reachFailureSnapshot(time.Now()); len(after) != 1 || !after[0].at.Equal(before[0].at) {
		t.Fatal("dial cleanup or reading renewed/erased the original observation", after)
	}
	if _, err := book.SetSeedEnabled(t.Context(), review.Key, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := g.reachFailureSnapshot(time.Now()); len(got) != 0 {
		t.Fatal("withdrawn approval retained negative reach", got)
	}
}
