package links

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/invite"
	"github.com/tanzir71/beacon/internal/links/addressbook"
)

type observedContacts struct {
	*ContactsService
	scanned chan struct{}
	once    sync.Once
}

func (s *observedContacts) Records(ctx context.Context, now time.Time) ([][]byte, error) {
	wires, err := s.ContactsService.Records(ctx, now)
	if err == nil {
		s.once.Do(func() { close(s.scanned) })
	}
	return wires, err
}

func TestAcceptedContactWakesEncryptedDeliveryWithoutDiscovery(t *testing.T) {
	var offerStarted, offerFinished, receiveStarted, receiveFinished atomic.Int64
	a, b := loopbackService(t, "tcp", nil), loopbackService(t, "tcp", nil)
	start := func(run func(context.Context) error, ready func() bool) {
		t.Helper()
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- run(ctx) }()
		t.Cleanup(func() {
			cancel()
			select {
			case err := <-done:
				if err != nil {
					t.Error(err)
				}
			case <-time.After(3 * time.Second):
				t.Error("local worker did not join")
			}
		})
		deadline := time.Now().Add(3 * time.Second)
		for !ready() {
			if time.Now().After(deadline) {
				t.Fatal("local worker not ready")
			}
			time.Sleep(time.Millisecond)
		}
	}
	bEvents := events.NewService(events.Options{Identity: b.opts.Identity, DatabasePath: filepath.Join(t.TempDir(), "messages.db")})
	const body = "Private queued message through a saved introduction"
	b.opts.Receive = func(ctx context.Context, sender string, payload []byte) error {
		receiveStarted.Store(time.Now().UnixMilli())
		defer func() { receiveFinished.Store(time.Now().UnixMilli()) }()
		if bytes.Contains(payload, []byte(body)) {
			t.Error("message plaintext reached transport")
		}
		return bEvents.Receive(ctx, sender, payload)
	}
	start(bEvents.Run, bEvents.Ready)
	startTestService(t, b)
	peerAvailable := make(chan string, MaxConnections)
	a.opts.PeerAvailable = peerAvailable
	aEvents := events.NewService(events.Options{Identity: a.opts.Identity, DatabasePath: filepath.Join(t.TempDir(), "messages.db"), PeerAvailable: peerAvailable, Deliver: func(ctx context.Context, recipient string, payload []byte) error {
		offerStarted.Store(time.Now().UnixMilli())
		defer func() { offerFinished.Store(time.Now().UnixMilli()) }()
		err := a.Send(ctx, recipient, payload)
		if errors.Is(err, ErrPeerUnavailable) || errors.Is(err, ErrNotRunning) || errors.Is(err, ErrBusy) {
			return events.ErrNoPath
		}
		return err
	}})
	start(aEvents.Run, aEvents.Ready)
	contacts := NewContactsService(a.opts.Identity, filepath.Join(t.TempDir(), "contacts.db"))
	start(contacts.Run, contacts.Ready)
	source := &observedContacts{ContactsService: contacts, scanned: make(chan struct{})}
	a.opts.Records = source
	startTestService(t, a)
	select {
	case <-source.scanned:
	case <-time.After(time.Second):
		t.Fatal("initial empty book was not scanned")
	}
	if len(a.Peers()) != 0 {
		t.Fatal("test unexpectedly discovered a peer")
	}
	message, err := aEvents.Send(t.Context(), b.opts.Identity.NostrPublicKey().Hex(), body)
	if err != nil || message.Status != "queued" {
		t.Fatal("message was not queued without a route", err)
	}
	now := time.Now()
	wire := routeRecord(t, b, b.Addresses(), now)
	text, err := invite.EncodeQR(wire, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := contacts.Accept(t.Context(), text, "Saved friend"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		messages, err := aEvents.Messages(t.Context(), b.opts.Identity.NostrPublicKey().Hex())
		if err != nil {
			t.Fatal(err)
		}
		if len(messages) == 1 && messages[0].Status == "delivered" && messages[0].Path == "beacon" {
			break
		}
		if time.Now().After(deadline) {
			t.Log("route/delivery timing", "deadline", deadline.UnixMilli(), "offer", offerStarted.Load(), offerFinished.Load(), "receive", receiveStarted.Load(), receiveFinished.Load(), "dial", a.DialSnapshot(), "peers", a.Peers())
			t.Fatal("accepted record did not wake queued encrypted delivery", messages)
		}
		time.Sleep(10 * time.Millisecond)
	}
	stored, err := bEvents.Messages(t.Context(), a.opts.Identity.NostrPublicKey().Hex())
	if err != nil || len(stored) != 1 || stored[0].Body != body {
		t.Fatal("recipient persistence missing", stored, err)
	}
	saved, err := contacts.List(t.Context())
	if err != nil || len(saved) != 1 || saved[0].VerifiedAt != 0 {
		t.Fatal("route incorrectly conferred human trust", err)
	}
	if got := a.DialSnapshot(); got.Counts.SignedRecord != 1 || got.Counts.LANDiscovery != 0 || got.Counts.Explicit != 0 {
		t.Fatal("record route lost source", got)
	}
}

func routeRecord(t *testing.T, s *Service, addresses []string, now time.Time) []byte {
	t.Helper()
	r := addressbook.Record{PublicKey: s.opts.Identity.NostrPublicKey().Hex(), PeerID: s.opts.Identity.PeerID().String(), Addresses: addresses, Roles: []string{}, IssuedAt: now.Unix(), ExpiresAt: now.Add(24 * time.Hour).Unix()}
	wire, err := addressbook.Sign(t.Context(), s.opts.Identity, r, now)
	if err != nil {
		t.Fatal(err)
	}
	return wire
}

func TestSignedBookRoutesRealHostsWithoutDiscovery(t *testing.T) {
	for _, transport := range []string{"tcp", "quic-v1"} {
		t.Run(transport, func(t *testing.T) {
			received := make(chan string, 1)
			a, b := loopbackService(t, transport, nil), loopbackService(t, transport, func(_ context.Context, _ string, payload []byte) error { received <- string(payload); return nil })
			startTestService(t, b)
			book, err := addressbook.Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), a.opts.Identity)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = book.Close() })
			now := time.Now()
			wire := routeRecord(t, b, b.Addresses(), now)
			if _, err := book.Import(t.Context(), wire, now); err != nil {
				t.Fatal(err)
			}
			a.opts.Records = book
			startTestService(t, a)
			deadline := time.Now().Add(5 * time.Second)
			for len(a.Peers()) != 1 || len(b.Peers()) != 1 {
				if time.Now().After(deadline) {
					t.Fatal("signed stored introduction never authenticated")
				}
				time.Sleep(time.Millisecond)
			}
			if err := a.Send(t.Context(), b.opts.Identity.NostrPublicKey().Hex(), []byte("record route")); err != nil {
				t.Fatal(err)
			}
			select {
			case got := <-received:
				if got != "record route" {
					t.Fatal(got)
				}
			case <-time.After(time.Second):
				t.Fatal("no recipient ACK")
			}
			if got := a.DialSnapshot(); got.Counts.SignedRecord != 1 || got.Counts.Explicit != 0 || got.Counts.LANDiscovery != 0 {
				t.Fatal("stored route used another source", got)
			}
		})
	}
}

type recordSourceSpy struct {
	*addressbook.Book
	reads    int
	attempts []time.Time
	due      []time.Time
	more     [][]byte
}

func (s *recordSourceSpy) Records(ctx context.Context, now time.Time) ([][]byte, error) {
	s.reads++
	wire, err := s.Book.Records(ctx, now)
	return append(wire, s.more...), err
}

func TestRecordRouterDoesNotRescanBeforeItsNextCheck(t *testing.T) {
	owner := testIdentity(t)
	book, err := addressbook.Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), owner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = book.Close() }()
	source := &recordSourceSpy{Book: book}
	router := recordRouter{source: source, localID: owner.PeerID()}
	now := time.Now()
	for i := 0; i < 100; i++ {
		if err := router.tick(t.Context(), now.Add(time.Duration(i)*time.Millisecond)); err != nil {
			t.Fatal(err)
		}
	}
	if source.reads != 1 {
		t.Fatal("unchanged idle book was rescanned before its next check", source.reads)
	}
}

func TestRecordRoutingRefusesHostileSourcesAndRetainsLANBoundary(t *testing.T) {
	owner, remote := testIdentity(t), loopbackService(t, "tcp", nil)
	book, err := addressbook.Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), owner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = book.Close() }()
	now := time.Now()
	public := routeRecord(t, remote, []string{"/ip4/203.0.113.1/tcp/443/p2p/" + remote.opts.Identity.PeerID().String()}, now)
	dns := routeRecord(t, remote, []string{"/dns4/untrusted.invalid/tcp/443/p2p/" + remote.opts.Identity.PeerID().String()}, now)
	local := routeRecord(t, remote, []string{"/ip4/127.0.0.1/tcp/1/p2p/" + remote.opts.Identity.PeerID().String()}, now)
	for _, tc := range []struct {
		name      string
		wires     [][]byte
		wantError bool
	}{
		{"unsigned", [][]byte{[]byte("untrusted")}, false},
		{"oversized", [][]byte{bytes.Repeat([]byte("!"), addressbook.MaxRecordBytes+1)}, false},
		{"off-link", [][]byte{public}, false},
		{"DNS", [][]byte{dns}, false},
		{"not stored", [][]byte{local}, true},
		{"too many", make([][]byte, addressbook.MaxRecords+1), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := &recordSourceSpy{Book: book, more: tc.wires}
			g := &lanGater{}
			calls := 0
			router := recordRouter{source: source, localID: owner.PeerID(), permits: g.permits, connected: func(peer.ID, string) bool { return false }, dial: func(context.Context, []byte, *addressbook.DialReservation) error { calls++; return nil }}
			if err := router.tick(t.Context(), now); (err != nil) != tc.wantError {
				t.Fatal("unexpected source disposition", err)
			}
			if calls != 0 || len(source.attempts) != 0 {
				t.Fatal("hostile/off-policy source reserved or dialled")
			}
		})
	}
}
func (s *recordSourceSpy) ReserveDial(ctx context.Context, wire []byte, now time.Time) (*addressbook.DialReservation, error) {
	reservation, err := s.Book.ReserveDial(ctx, wire, now)
	if reservation.Granted() {
		s.attempts = append(s.attempts, now)
		s.due = append(s.due, reservation.NextAttempt())
	}
	return reservation, err
}

func TestRecordSchedulerHasProvenanceAcross10000Ticks(t *testing.T) {
	owner := loopbackService(t, "tcp", nil)
	remote := loopbackService(t, "tcp", nil)
	path := filepath.Join(t.TempDir(), "book.db")
	book, err := addressbook.Open(t.Context(), path, owner.opts.Identity)
	if err != nil {
		t.Fatal(err)
	}
	source := &recordSourceSpy{Book: book, more: [][]byte{[]byte("untrusted record")}}
	t.Cleanup(func() { _ = source.Close() })
	now := time.Now().Truncate(time.Second)
	address := ma.StringCast("/ip4/127.0.0.1/tcp/1")
	wire := routeRecord(t, remote, []string{address.String() + "/p2p/" + remote.opts.Identity.PeerID().String()}, now)
	if _, err := book.Import(t.Context(), wire, now); err != nil {
		t.Fatal(err)
	}
	tickTime := now
	g := &lanGater{sourceNowForTest: func() time.Time { return tickTime }}
	backend := &sourceCheckingTransport{}
	dialer := &dialLimitedTransport{Transport: backend, gater: g}
	router := recordRouter{source: source, localID: owner.opts.Identity.PeerID(), permits: g.permits, connected: func(peer.ID, string) bool { return false }, dial: func(ctx context.Context, wire []byte, receipt *addressbook.DialReservation) error {
		info, _, _, err := recordIntroduction(wire, time.Now())
		if err != nil {
			return err
		}
		revoke, err := g.authorize(ctx, info, dialSignedRecord, wire, receipt)
		if err != nil {
			return err
		}
		defer revoke()
		_, err = dialer.Dial(ctx, info.Addrs[0], info.ID)
		return err
	}}
	for i := 0; i < 10000; i++ {
		tickTime = now.Add(time.Duration(i) * time.Second)
		if err := router.tick(t.Context(), tickTime); err != nil {
			t.Fatal(err)
		}
		if i%1000 == 999 {
			if err := source.Close(); err != nil {
				t.Fatal(err)
			}
			source.Book, err = addressbook.Open(t.Context(), path, owner.opts.Identity)
			if err != nil {
				t.Fatal(err)
			}
			router.cursor = 0
			router.nextCheck = time.Time{}
		}
	}
	if n := int(backend.calls.Load()); n < 4 || n != len(source.attempts) || n != len(backend.proofs) {
		t.Fatal("unexpected scheduler/backend accounting", n, len(source.attempts))
	}
	for i, proof := range backend.proofs {
		if proof.Source != dialSignedRecord || len(proof.RecordID) != 64 || proof.PublicKey != remote.opts.Identity.NostrPublicKey().Hex() {
			t.Fatal("untagged/wrong signed route", proof)
		}
		if i > 0 && source.attempts[i].Before(source.due[i-1]) {
			t.Fatal("stale address retried inside backoff step")
		}
	}
	before := backend.calls.Load()
	if err := router.tick(t.Context(), now.Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if backend.calls.Load() != before {
		t.Fatal("expired signed address was dialled")
	}
}
