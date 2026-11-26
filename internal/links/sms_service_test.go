package links

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/invite"
	"github.com/tanzir71/beacon/internal/links/addressbook"
)

func TestSMSInviteUsesExistingSignatureAndAcceptedContactLifecycle(t *testing.T) {
	owner, other := testIdentity(t), testIdentity(t)
	a, b := NewContactsService(owner, filepath.Join(t.TempDir(), "a.db")), NewContactsService(other, filepath.Join(t.TempDir(), "b.db"))
	for _, s := range []*ContactsService{a, b} {
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- s.Run(ctx) }()
		t.Cleanup(func() {
			cancel()
			select {
			case err := <-done:
				if err != nil {
					t.Error(err)
				}
			case <-time.After(3 * time.Second):
				t.Error("store did not join")
			}
		})
		deadline := time.Now().Add(3 * time.Second)
		for !s.Ready() && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		if !s.Ready() {
			t.Fatal("store did not become ready")
		}
	}
	addresses := []string{"/ip4/192.168.1.7/tcp/4001/p2p/" + owner.PeerID().String(), "/ip6/2001:db8::7/udp/4001/quic-v1/p2p/" + owner.PeerID().String()}
	before := slices.Clone(addresses)
	code, err := a.CreateSMSInvite(t.Context(), addresses)
	if err != nil || code.Format != "sms" || len(code.PNG) != 0 || code.Characters > 160 || !slices.Equal(addresses, before) {
		t.Fatal("SMS publication", code.Characters, err)
	}
	wire, err := invite.DecodeSMS(code.Text, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	r, err := addressbook.Verify(wire, time.Now())
	if err != nil || r.PeerID != owner.PeerID().String() || len(r.Addresses) != 1 || r.Addresses[0] != addresses[1] {
		t.Fatal("wrong compact identity/endpoint", r, err)
	}
	if err := b.Accept(t.Context(), code.Text, "SMS friend"); err != nil {
		t.Fatal(err)
	}
	contacts, err := b.List(t.Context())
	if err != nil || len(contacts) != 1 || contacts[0].VerifiedAt != 0 || contacts[0].PublicKey != owner.NostrPublicKey().Hex() {
		t.Fatal("SMS bypassed contact trust", contacts, err)
	}
}
