package links

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/addressbook"
)

func approvedSeedRoute(t *testing.T, book *addressbook.Book, target *Service, addresses []string) (addressbook.SeedRoute, addressbook.SeedReview) {
	t.Helper()
	now := time.Now()
	curator := testIdentity(t)
	m := addressbook.SeedManifest{Version: 1, ID: "test-list", Name: "Lighthouses <literal>", IssuedAt: now.Unix(), ExpiresAt: now.Add(30 * 24 * time.Hour).Unix(), Entries: []addressbook.SeedEntry{{PublicKey: target.opts.Identity.NostrPublicKey().Hex(), PeerID: target.opts.Identity.PeerID().String(), Addresses: addresses, Roles: []string{"rendezvous"}}}}
	wire, err := addressbook.CreateSeedBundle(t.Context(), curator, m, now)
	if err != nil {
		t.Fatal(err)
	}
	review, err := addressbook.ReviewSeedBundle(wire, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := book.ImportSeedBundle(t.Context(), wire, review.Digest, now); err != nil {
		t.Fatal(err)
	}
	routes, err := book.SeedRoutes(t.Context(), now)
	if err != nil || len(routes) != 1 {
		t.Fatal("missing approved route", err)
	}
	return routes[0], review
}

func TestApprovedSeedListBootstrapsLANWithoutASubjectSignedRecord(t *testing.T) {
	for _, transport := range []string{"tcp", "quic-v1"} {
		t.Run(transport, func(t *testing.T) {
			a, book := recordTestService(t, transport)
			b, _ := recordTestService(t, transport)
			startTestService(t, b)
			approvedSeedRoute(t, book, b, b.Addresses())
			if records, err := book.Records(t.Context(), time.Now()); err != nil || len(records) != 0 {
				t.Fatal("curator approval forged a subject signature", err)
			}
			startTestService(t, a)
			deadline := time.Now().Add(5 * time.Second)
			for len(a.Peers()) == 0 {
				if time.Now().After(deadline) {
					t.Fatal("approved seed never authenticated")
				}
				time.Sleep(time.Millisecond)
			}
			if got := a.DialSnapshot().Counts; got.ApprovedSeed != 1 || got.SignedRecord != 0 || got.Explicit != 0 || got.LANDiscovery != 0 {
				t.Fatal("seed source was not traced distinctly", got)
			}
			if contacts, err := book.Contacts(t.Context()); err != nil || len(contacts) != 0 {
				t.Fatal("list granted human trust", err)
			}
		})
	}
}

func TestDisablingSeedListCancelsWaitingTransportBeforeIO(t *testing.T) {
	target := loopbackService(t, "tcp", nil)
	owner := testIdentity(t)
	book, err := addressbook.Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), owner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = book.Close() }()
	address := ma.StringCast("/ip4/127.0.0.1/tcp/1")
	route, review := approvedSeedRoute(t, book, target, []string{address.String() + "/p2p/" + target.opts.Identity.PeerID().String()})
	receipt, err := book.ReserveSeedDial(t.Context(), route, time.Now())
	if err != nil || !receipt.Granted() {
		t.Fatal(err)
	}
	g := &lanGater{window: time.Now().Add(10 * time.Second), dials: 8}
	info := peer.AddrInfo{ID: target.opts.Identity.PeerID(), Addrs: []ma.Multiaddr{address}}
	revoke, err := g.authorize(t.Context(), info, dialApprovedSeed, nil, receipt)
	if err != nil {
		t.Fatal(err)
	}
	defer revoke()
	backend := &sourceCheckingTransport{}
	dialer := &dialLimitedTransport{Transport: backend, gater: g}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := dialer.Dial(ctx, address, info.ID); done <- err }()
	deadline := time.Now().Add(time.Second)
	for {
		g.mu.Lock()
		waiting := g.pendingDials[info.ID] != nil
		g.mu.Unlock()
		if waiting {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("dial never reached its bounded wait")
		}
		time.Sleep(time.Millisecond)
	}
	if _, err := book.SetSeedEnabled(t.Context(), review.Key, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil || errors.Is(err, context.DeadlineExceeded) {
			t.Fatal("disable did not cancel promptly", err)
		}
	case <-time.After(time.Second):
		t.Fatal("disabled list retained a waiting dial")
	}
	if backend.calls.Load() != 0 || g.allowedDials != 0 {
		t.Fatal("disabled list spent I/O credits")
	}
}

func TestApprovedSeedAuthorityIsExactSingleUseAndPolicyLimited(t *testing.T) {
	target := loopbackService(t, "tcp", nil)
	book, err := addressbook.Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), testIdentity(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = book.Close() }()
	address := ma.StringCast("/ip4/127.0.0.1/tcp/1")
	route, review := approvedSeedRoute(t, book, target, []string{address.String() + "/p2p/" + target.opts.Identity.PeerID().String()})
	receipt, err := book.ReserveSeedDial(t.Context(), route, time.Now())
	if err != nil || !receipt.Granted() {
		t.Fatal(err)
	}
	g := &lanGater{}
	info := peer.AddrInfo{ID: target.opts.Identity.PeerID(), Addrs: []ma.Multiaddr{address}}
	if revoke, err := g.authorize(t.Context(), info, dialApprovedSeed, nil); err == nil {
		revoke()
		t.Fatal("source string replaced approval")
	}
	wrong := peer.AddrInfo{ID: info.ID, Addrs: []ma.Multiaddr{ma.StringCast("/ip4/127.0.0.1/tcp/2")}}
	if revoke, err := g.authorize(t.Context(), wrong, dialApprovedSeed, nil, receipt); err == nil {
		revoke()
		t.Fatal("approval widened address")
	}
	wrong.ID = testIdentity(t).PeerID()
	wrong.Addrs = info.Addrs
	if revoke, err := g.authorize(t.Context(), wrong, dialApprovedSeed, nil, receipt); err == nil {
		revoke()
		t.Fatal("approval widened target")
	}
	backend := &sourceCheckingTransport{}
	dialer := &dialLimitedTransport{Transport: backend, gater: g}
	revoke, err := g.authorize(t.Context(), info, dialApprovedSeed, nil, receipt)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dialer.Dial(t.Context(), address, info.ID); !errors.Is(err, ErrRejected) {
		t.Fatal(err)
	}
	if len(backend.proofs) != 1 || backend.proofs[0].Source != dialApprovedSeed || backend.proofs[0].SeedListKey != review.Key || backend.proofs[0].RecordID != review.Digest || backend.proofs[0].PublicKey != route.Entry.PublicKey {
		t.Fatal("backend lost exact curator origin", backend.proofs)
	}
	if _, err := dialer.Dial(t.Context(), address, info.ID); !errors.Is(err, ErrNoIntroduction) {
		t.Fatal("address retried within its lease", err)
	}
	revoke()
	copyReceipt := *receipt
	if revoke, err := g.authorize(t.Context(), info, dialApprovedSeed, nil, &copyReceipt); err == nil {
		revoke()
		t.Fatal("copied receipt gained another lease")
	}
	if backend.calls.Load() != 1 {
		t.Fatal("refused work performed I/O")
	}

	// A fully signed, approved public address still cannot open the current LAN gate.
	wanBook, err := addressbook.Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), testIdentity(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = wanBook.Close() }()
	wanAddress := ma.StringCast("/ip4/203.0.113.8/tcp/443")
	wanRoute, _ := approvedSeedRoute(t, wanBook, target, []string{wanAddress.String() + "/p2p/" + info.ID.String()})
	wanReceipt, err := wanBook.ReserveSeedDial(t.Context(), wanRoute, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if revoke, err := g.authorize(t.Context(), peer.AddrInfo{ID: info.ID, Addrs: []ma.Multiaddr{wanAddress}}, dialApprovedSeed, nil, wanReceipt); !errors.Is(err, errLANOnly) {
		if revoke != nil {
			revoke()
		}
		t.Fatal("seed approval widened LAN policy", err)
	}
}

func TestApprovedSeedImportWakesOwnedRoutingAfterTransportStarts(t *testing.T) {
	a := loopbackService(t, "tcp", nil)
	b := loopbackService(t, "tcp", nil)
	contacts := NewContactsService(a.opts.Identity, filepath.Join(t.TempDir(), "book.db"))
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- contacts.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("seed store worker did not join")
		}
	})
	deadline := time.Now().Add(3 * time.Second)
	for !contacts.Ready() {
		if time.Now().After(deadline) {
			t.Fatal("seed store not ready")
		}
		time.Sleep(time.Millisecond)
	}
	a.opts.Records = contacts
	startTestService(t, b)
	startTestService(t, a)
	now := time.Now()
	m := addressbook.SeedManifest{Version: 1, ID: "live-import", Name: "Local lighthouses", IssuedAt: now.Unix(), ExpiresAt: now.Add(24 * time.Hour).Unix(), Entries: []addressbook.SeedEntry{{PublicKey: b.opts.Identity.NostrPublicKey().Hex(), PeerID: b.opts.Identity.PeerID().String(), Addresses: b.Addresses(), Roles: []string{"rendezvous"}}}}
	wire, err := addressbook.CreateSeedBundle(t.Context(), testIdentity(t), m, now)
	if err != nil {
		t.Fatal(err)
	}
	review, err := addressbook.ReviewSeedBundle(wire, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := contacts.ImportSeedBundle(t.Context(), wire, review.Digest, now); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for len(a.Peers()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("live approval did not wake routing")
		}
		time.Sleep(time.Millisecond)
	}
	if a.DialSnapshot().Counts.ApprovedSeed != 1 {
		t.Fatal("live import bypassed seed admission")
	}
}
