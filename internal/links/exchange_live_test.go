package links

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/addressbook"
)

func TestPeerExchangeFreshPublicationDoesNotBorrowPreviousRegistration(t *testing.T) {
	a, _ := recordTestService(t, "tcp")
	b, book := recordTestService(t, "tcp")
	startTestService(t, b)
	startTestService(t, a)
	waitRecordPublication(t, a)
	waitRecordPublication(t, b)
	if err := a.ConnectLAN(t.Context(), b.opts.Identity.PeerID().String(), b.Addresses()); err != nil {
		t.Fatal(err)
	}
	if _, err := a.scope.exchange.exchange(t.Context(), b.opts.Identity.PeerID(), 0); err != nil {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := a.scope.exchange.exchange(canceled, b.opts.Identity.PeerID(), 0); !errors.Is(err, context.Canceled) {
		t.Fatal("cached registration ignored caller cancellation", err)
	}
	before, err := a.LocalRecord(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := a.scope.h.Network().Listen(ma.StringCast("/ip4/127.0.0.1/tcp/0")); err != nil {
		t.Fatal(err)
	}
	var changed []byte
	deadline := time.Now().Add(5 * time.Second)
	for {
		if err := a.scope.exchange.refreshPublication(time.Now()); err != nil {
			t.Fatal(err)
		}
		changed, _ = a.LocalRecord(t.Context())
		if len(changed) > 0 && !bytes.Equal(before, changed) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("actual new listener was not published")
		}
		time.Sleep(time.Millisecond)
	}
	if _, err := a.scope.exchange.exchange(t.Context(), b.opts.Identity.PeerID(), 0); err != nil {
		t.Fatal(err)
	}
	registered, err := book.Record(t.Context(), a.opts.Identity.NostrPublicKey().Hex(), time.Now())
	if err != nil || !bytes.Equal(registered, changed) {
		t.Fatal("old registration hid the actual changed publication", err)
	}
}

func TestPeerExchangeRefusesBadLastSignatureBeforeAnyImport(t *testing.T) {
	a, book := recordTestService(t, "tcp")
	b, c := loopbackService(t, "tcp", nil), loopbackService(t, "tcp", nil)
	startTestService(t, b)
	now := time.Now()
	valid := routeRecord(t, b, b.Addresses(), now)
	bad := routeRecord(t, c, []string{"/ip4/127.0.0.1/tcp/1/p2p/" + c.opts.Identity.PeerID().String()}, now)
	var event nostr.Event
	if err := json.Unmarshal(bad, &event); err != nil {
		t.Fatal(err)
	}
	event.Sig[0] ^= 1
	bad, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := json.Marshal(exchangeResponse{Records: []json.RawMessage{valid, bad}})
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan struct{}, 1)
	scope := b.scope
	scope.h.SetStreamHandler(recordExchangeProtocol, func(stream network.Stream) {
		if !scope.admit() {
			_ = stream.Reset()
			return
		}
		defer scope.release()
		defer func() { _ = stream.Close() }()
		_ = stream.SetDeadline(time.Now().Add(3 * time.Second))
		var header [4]byte
		if _, err := io.ReadFull(stream, header[:]); err != nil {
			return
		}
		n := binary.BigEndian.Uint32(header[:])
		if n > 65532 {
			return
		}
		if _, err := io.CopyN(io.Discard, stream, int64(n)); err != nil {
			return
		}
		binary.BigEndian.PutUint32(header[:], uint32(len(reply))) // #nosec G115 -- two bounded test records.
		if _, err := stream.Write(header[:]); err != nil {
			return
		}
		if _, err := stream.Write(reply); err != nil {
			return
		}
		select {
		case served <- struct{}{}:
		default:
		}
	})
	startTestService(t, a)
	waitRecordPublication(t, a)
	if err := a.ConnectLAN(t.Context(), b.opts.Identity.PeerID().String(), b.Addresses()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-served:
	case <-time.After(5 * time.Second):
		t.Fatal("malicious response was not exercised")
	}
	deadline := time.Now().Add(time.Second)
	for a.RecordSnapshot().Refused == 0 {
		if time.Now().After(deadline) {
			t.Fatal("bad signature was not refused")
		}
		time.Sleep(time.Millisecond)
	}
	if records, err := book.Records(t.Context(), time.Now()); err != nil || len(records) != 0 {
		t.Fatal("bad response caused a partial import", len(records), err)
	}
	if a.RecordSnapshot().Imported != 0 {
		t.Fatal("invalid response claimed imported records")
	}
}

func recordTestService(t *testing.T, transport string) (*Service, *addressbook.Book) {
	t.Helper()
	s := loopbackService(t, transport, nil)
	book, err := addressbook.Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), s.opts.Identity)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = book.Close() })
	s.opts.Records = book
	return s, book
}

func waitRecordPublication(t *testing.T, s *Service) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !s.RecordSnapshot().Available {
		if time.Now().After(deadline) {
			t.Fatal("publication not available")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestPeerExchangeGivesNothingBeforeBeaconAuthentication(t *testing.T) {
	a, _ := recordTestService(t, "tcp")
	b, _ := recordTestService(t, "tcp")
	startTestService(t, a)
	startTestService(t, b)
	waitRecordPublication(t, a)
	waitRecordPublication(t, b)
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
	stream, err := a.scope.h.NewStream(network.WithNoDial(t.Context(), "record authentication audit"), info.ID, recordExchangeProtocol)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stream.Reset() }()
	_ = stream.SetReadDeadline(time.Now().Add(2 * time.Second))
	var data [4]byte
	if n, err := stream.Read(data[:]); n != 0 || err == nil {
		t.Fatal("unauthenticated peer received data", n, err)
	}
	deadline := time.Now().Add(time.Second)
	for b.RecordSnapshot().Refused == 0 {
		if time.Now().After(deadline) {
			t.Fatal("stream was not actively refused")
		}
		time.Sleep(time.Millisecond)
	}
	b.exchangeBudget.mu.Lock()
	count := len(b.exchangeBudget.peers)
	b.exchangeBudget.mu.Unlock()
	if count != 0 {
		t.Fatal("unauthenticated request allocated quota state")
	}
	introduceTestPeer(t, a, b)
	deadline = time.Now().Add(5 * time.Second)
	for b.RecordSnapshot().Completed == 0 {
		if time.Now().After(deadline) {
			t.Fatal("authenticated exchange never completed")
		}
		time.Sleep(time.Millisecond)
	}
	for b.exchangeBudget.request(a.opts.Identity.PeerID(), time.Now()) {
	}
	denied, err := a.scope.h.NewStream(network.WithNoDial(t.Context(), "record quota audit"), info.ID, recordExchangeProtocol)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = denied.Reset() }()
	_ = denied.SetReadDeadline(time.Now().Add(2 * time.Second))
	if n, err := denied.Read(data[:]); n != 0 || err == nil {
		t.Fatal("exhausted peer received records", n, err)
	}
}

func TestPeerExchangeLearnsThirdPartyRecordWithoutContactMetadata(t *testing.T) {
	for _, transport := range []string{"tcp", "quic-v1"} {
		t.Run(transport, func(t *testing.T) {
			a, aBook := recordTestService(t, transport)
			b, bBook := recordTestService(t, transport)
			c, _ := recordTestService(t, transport)
			startTestService(t, c)
			now := time.Now()
			wire := routeRecord(t, c, c.Addresses(), now)
			if _, err := bBook.Accept(t.Context(), wire, "Private friend <literal>", now); err != nil {
				t.Fatal(err)
			}
			number, err := identity.SafetyNumber(b.opts.Identity.NostrPublicKey().Hex(), c.opts.Identity.NostrPublicKey().Hex())
			if err != nil {
				t.Fatal(err)
			}
			if err := bBook.Confirm(t.Context(), c.opts.Identity.NostrPublicKey().Hex(), number, now); err != nil {
				t.Fatal(err)
			}
			startTestService(t, b)
			startTestService(t, a)
			waitRecordPublication(t, a)
			waitRecordPublication(t, b)
			if err := a.ConnectLAN(t.Context(), b.opts.Identity.PeerID().String(), b.Addresses()); err != nil {
				t.Fatal(err)
			}
			deadline := time.Now().Add(8 * time.Second)
			for {
				found := false
				for _, p := range a.Peers() {
					if p.NostrPublicKey == c.opts.Identity.NostrPublicKey().Hex() {
						found = true
					}
				}
				if found {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("third-party signed record did not reach the real router")
				}
				time.Sleep(10 * time.Millisecond)
			}
			records, err := aBook.Records(t.Context(), time.Now())
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, raw := range records {
				r, err := addressbook.Verify(raw, time.Now())
				if err != nil {
					t.Fatal(err)
				}
				if r.PublicKey == c.opts.Identity.NostrPublicKey().Hex() {
					found = true
				}
			}
			if !found {
				t.Fatal("third-party record was not persisted")
			}
			if contacts, err := aBook.Contacts(t.Context()); err != nil || len(contacts) != 0 {
				t.Fatal("peer exchange imported private contact trust", contacts, err)
			}
			if err := a.Send(t.Context(), c.opts.Identity.NostrPublicKey().Hex(), nil); !errors.Is(err, ErrRejected) {
				t.Fatal("learned route did not reach the real recipient", err)
			}
		})
	}
}

func TestLivePublicationTracksListenerChangeAndStopsWithScope(t *testing.T) {
	s, _ := recordTestService(t, "tcp")
	stop, done := startTestService(t, s)
	waitRecordPublication(t, s)
	before := s.RecordSnapshot().IssuedAt
	if err := s.scope.h.Network().Listen(ma.StringCast("/ip4/127.0.0.1/tcp/0")); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(8 * time.Second)
	for s.RecordSnapshot().IssuedAt <= before {
		if time.Now().After(deadline) {
			t.Fatal("listener change did not republish")
		}
		time.Sleep(10 * time.Millisecond)
	}
	stop()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("publication worker did not join")
	}
	if s.RecordSnapshot().Available {
		t.Fatal("stopped transport retained current publication evidence")
	}
}
