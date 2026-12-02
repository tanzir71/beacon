package links

import (
	"errors"
	"slices"
	"testing"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/p2p/protocol/autonatv2"
	ma "github.com/multiformats/go-multiaddr"
)

func TestObservationScheduleSmoke(t *testing.T) {
	quic := ma.StringCast("/ip4/198.18.0.1/udp/4001/quic-v1")
	tcp := ma.StringCast("/ip4/198.18.0.1/tcp/4001")
	var candidates []ma.Multiaddr
	for _, address := range []ma.Multiaddr{tcp, quic, tcp, ma.StringCast("/ip4/198.18.0.1/udp/4002/quic-v1"), ma.StringCast("/ip4/198.18.0.1/udp/4003/quic-v1"), ma.StringCast("/ip4/198.18.0.1/udp/4004/quic-v1")} {
		candidates = addObservationCandidate(candidates, address)
	}
	if len(candidates) != maxPublicAddresses || !candidates[0].Equal(quic) || !slices.ContainsFunc(candidates, func(address ma.Multiaddr) bool { return address.Equal(tcp) }) {
		t.Fatal("listener order or capacity discarded QUIC preference/TCP fallback", candidates)
	}
	var plan observationPlan
	pair := []ma.Multiaddr{quic, tcp}
	head := func(connection string, addresses []ma.Multiaddr) ma.Multiaddr {
		t.Helper()
		requests := plan.requests(connection, addresses)
		if len(requests) != len(addresses) {
			t.Fatal("candidate count changed", requests)
		}
		return requests[0].Addr
	}
	if !head("original", pair).Equal(quic) {
		t.Fatal("new source did not start with QUIC")
	}
	plan.complete(autonatv2.Result{Addr: quic, Reachability: network.ReachabilityPrivate}, nil)
	if !head("original", pair).Equal(tcp) {
		t.Fatal("failed QUIC check never reached TCP fallback")
	}
	plan.complete(autonatv2.Result{}, autonatv2.ErrNoPeers)
	if !head("original", pair).Equal(tcp) {
		t.Fatal("SDK throttle consumed fallback progress")
	}
	plan.complete(autonatv2.Result{Addr: tcp, Reachability: network.ReachabilityPublic}, nil)
	if !head("original", pair).Equal(tcp) || !head("replacement", pair).Equal(quic) {
		t.Fatal("verified fallback was lost or borrowed by a replacement source")
	}
	plan.complete(autonatv2.Result{}, errors.New("callback timed out"))
	if !head("replacement", pair).Equal(tcp) || !head("replacement", []ma.Multiaddr{quic}).Equal(quic) {
		t.Fatal("error fallback or changed-listener reset failed")
	}
}
