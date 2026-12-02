package links

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestPeerPolicyRefreshOnlySignalsOwnedWork(t *testing.T) {
	s := NewService(Options{})
	s.RefreshPolicy()
	if s.Ready() {
		t.Fatal("policy refresh started a transport")
	}
	r := &serviceScope{ctx: t.Context(), policyWake: make(chan struct{}, 1), routingWake: make(chan struct{}, 1)}
	s.scope = r
	for range 10 {
		s.RefreshPolicy()
	}
	if len(r.policyWake) != 1 || len(r.routingWake) != 1 {
		t.Fatal("policy refresh lost or accumulated work")
	}
	// No host or native connection exists in this fixture. Socket work in
	// RefreshPolicy itself would fail instead of reaching these wake checks.
}

func TestPeerPolicyWorkerPanicIsContainedAndJoined(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s := NewService(Options{})
	r := &serviceScope{ctx: ctx, policyWake: make(chan struct{}, 1), routingWake: make(chan struct{}, 1), failures: make(chan error, 3),
		gater: &lanGater{allowWAN: func() bool { panic("private policy canary 86472") }}}
	s.scope = r
	s.startPeerPolicy(r)
	s.RefreshPolicy()
	select {
	case err := <-r.failures:
		if err == nil || strings.Contains(err.Error(), "86472") {
			t.Fatal("policy panic leaked details or lost its failure", err)
		}
	case <-time.After(time.Second):
		t.Fatal("policy worker panic escaped its owner")
	}
	cancel()
	r.wg.Wait()
}

func TestInternetOnlyPeerServiceRefusesLANIntroduction(t *testing.T) {
	for _, protocol := range []string{"tcp", "quic-v1"} {
		t.Run(protocol, func(t *testing.T) {
			receiver := loopbackService(t, protocol, nil)
			receiver.opts.AllowOutbound = func() bool { return false }
			receiver.opts.AllowWAN = func() bool { return true }
			startTestService(t, receiver)
			sender := loopbackService(t, protocol, nil)
			startTestService(t, sender)
			if err := sender.ConnectLAN(t.Context(), receiver.opts.Identity.PeerID().String(), receiver.Addresses()); err == nil {
				t.Fatal("Internet-only host accepted a Beacon-family introduction")
			}
			if !receiver.Ready() || len(receiver.Peers()) != 0 || receiver.DialSnapshot().LANPeers != 0 {
				t.Fatal("Internet-only host stopped or invented allowed LAN evidence", receiver.DialSnapshot())
			}
		})
	}
}
