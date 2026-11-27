package links

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/bundle"
	"github.com/tanzir71/beacon/internal/invite"
	"github.com/tanzir71/beacon/internal/links/addressbook"
)

func startOfflineContacts(t *testing.T, s *ContactsService) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	var once sync.Once
	stop := func() {
		once.Do(func() {
			cancel()
			select {
			case err := <-done:
				if err != nil {
					t.Error(err)
				}
			case <-time.After(3 * time.Second):
				t.Error("contact owner did not join")
			}
		})
	}
	t.Cleanup(stop)
	deadline := time.Now().Add(3 * time.Second)
	for !s.Ready() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !s.Ready() {
		t.Fatal("contact owner did not become ready")
	}
	return stop
}

func TestContactsOfflineEncryptedTransferRetriesACachedArchiveAfterOwnerStarts(t *testing.T) {
	a, b, c, d := testIdentity(t), testIdentity(t), testIdentity(t), testIdentity(t)
	source := NewContactsService(a, filepath.Join(t.TempDir(), "source.db"))
	target := NewContactsService(b, filepath.Join(t.TempDir(), "target.db"))
	startOfflineContacts(t, source)
	now := time.Now()
	for _, item := range []struct {
		public, peer string
		saved        bool
	}{{c.NostrPublicKey().Hex(), c.PeerID().String(), true}, {d.NostrPublicKey().Hex(), d.PeerID().String(), false}} {
		id := c
		if !item.saved {
			id = d
		}
		r := addressbook.Record{PublicKey: item.public, PeerID: item.peer, Addresses: []string{"/ip4/192.168.1.7/tcp/4001/p2p/" + item.peer}, Roles: []string{}, IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix()}
		wire, err := addressbook.Sign(t.Context(), id, r, now)
		if err != nil {
			t.Fatal(err)
		}
		if item.saved {
			text, err := invite.EncodeQR(wire, now)
			if err != nil {
				t.Fatal(err)
			}
			if err := source.Accept(t.Context(), text, "source-private-label"); err != nil {
				t.Fatal(err)
			}
		} else if _, err := source.Import(t.Context(), wire, now); err != nil {
			t.Fatal(err)
		}
	}
	saved, err := source.List(t.Context())
	if err != nil || len(saved) != 1 {
		t.Fatal(saved, err)
	}
	if err := source.Confirm(t.Context(), saved[0].PublicKey, saved[0].SafetyNumber); err != nil {
		t.Fatal(err)
	}
	wire, err := source.ExportOffline(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "usb.beacon")
	const passphrase = "carry these contacts by usb"
	if err := bundle.ExportEncrypted(t.Context(), archive, a, bundle.Content{AddressBook: wire}, passphrase); err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(t.TempDir(), "private-cache")
	first, err := bundle.ImportEncrypted(t.Context(), archive, cache, passphrase)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := target.MergeOffline(t.Context(), first.AddressBook, now); !errors.Is(err, ErrContactsUnavailable) {
		t.Fatal("unstarted owner accepted merge", err)
	}
	if _, err := target.ExportOffline(t.Context()); !errors.Is(err, ErrContactsUnavailable) {
		t.Fatal("unstarted owner exported data", err)
	}
	stop := startOfflineContacts(t, target)
	<-target.changes // Run's initial routing wake.
	second, err := bundle.ImportEncrypted(t.Context(), archive, cache, passphrase)
	if err != nil || !second.AlreadyImported || second.BundleID != first.BundleID {
		t.Fatal("cached archive retry", err)
	}
	result, err := target.MergeOffline(t.Context(), second.AddressBook, now)
	if err != nil || result.Records != 2 || result.Contacts != 1 {
		t.Fatal("cached bytes were mistaken for applied owner state", result, err)
	}
	select {
	case <-target.changes:
	default:
		t.Fatal("committed record/choice changes did not wake routing")
	}
	if result, err := target.MergeOffline(t.Context(), second.AddressBook, now); err != nil || result != (addressbook.OfflineMergeResult{}) {
		t.Fatal("duplicate merge changed owner state", result, err)
	}
	select {
	case <-target.changes:
		t.Fatal("duplicate merge woke routing")
	default:
	}
	contacts, err := target.List(t.Context())
	if err != nil || len(contacts) != 1 || contacts[0].PublicKey != c.NostrPublicKey().Hex() || contacts[0].Name != "" || contacts[0].VerifiedAt != 0 {
		t.Fatal("learned peers, remote names or comparisons became local trust", contacts, err)
	}
	stop()
	if _, err := target.ExportOffline(t.Context()); !errors.Is(err, ErrContactsUnavailable) {
		t.Fatal("retired owner exported contacts", err)
	}
	startOfflineContacts(t, target)
	contacts, err = target.List(t.Context())
	if err != nil || len(contacts) != 1 || contacts[0].PublicKey != c.NostrPublicKey().Hex() || contacts[0].VerifiedAt != 0 {
		t.Fatal("restart changed imported identity or trust", contacts, err)
	}
}
