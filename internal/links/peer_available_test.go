package links

import (
	"context"
	"testing"
	"time"
)

func TestAuthenticatedConnectionsNotifyOncePerConnection(t *testing.T) {
	for _, protocol := range []string{"tcp", "quic-v1"} {
		t.Run(protocol, func(t *testing.T) {
			a := loopbackService(t, protocol, nil)
			b := loopbackService(t, protocol, func(context.Context, string, []byte) error { return nil })
			ah, bh := make(chan string, 1), make(chan string, 1)
			a.opts.PeerAvailable, b.opts.PeerAvailable = ah, bh
			startTestService(t, a)
			startTestService(t, b)
			check := func() {
				t.Helper()
				for _, pair := range []struct {
					hints  <-chan string
					public string
				}{{ah, b.opts.Identity.NostrPublicKey().Hex()}, {bh, a.opts.Identity.NostrPublicKey().Hex()}} {
					select {
					case public := <-pair.hints:
						if public != pair.public {
							t.Fatal("availability did not retain the authenticated identity", public)
						}
					case <-time.After(time.Second):
						t.Fatal("new authenticated connection did not wake delivery")
					}
				}
			}
			introduceTestPeer(t, a, b)
			check()
			for range 3 {
				if err := a.Send(t.Context(), b.opts.Identity.NostrPublicKey().Hex(), []byte("existing connection")); err != nil {
					t.Fatal(err)
				}
			}
			if len(ah) != 0 || len(bh) != 0 {
				t.Fatal("existing streams repeatedly reset retry scheduling")
			}
			if err := a.scope.h.Network().ClosePeer(b.opts.Identity.PeerID()); err != nil {
				t.Fatal(err)
			}
			deadline := time.Now().Add(time.Second)
			for len(a.Peers()) != 0 || len(b.Peers()) != 0 {
				if time.Now().After(deadline) {
					t.Fatal("closed connection retained live evidence")
				}
				time.Sleep(time.Millisecond)
			}
			introduceTestPeer(t, a, b)
			check()
		})
	}
}
