package links

import (
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/transport"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/addressbook"
)

func reserveProvenanceRecord(t *testing.T, wire []byte, now time.Time) *addressbook.DialReservation {
	t.Helper()
	book, err := addressbook.Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), testIdentity(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = book.Close() })
	if _, err := book.Import(t.Context(), wire, now); err != nil {
		t.Fatal(err)
	}
	receipt, err := book.ReserveDial(t.Context(), wire, now)
	if err != nil || !receipt.Granted() {
		t.Fatal("no durable reservation", err)
	}
	return receipt
}

type sourceCheckingTransport struct {
	transport.Transport
	calls  atomic.Int32
	proofs []dialProvenance
}

func (b *sourceCheckingTransport) Dial(ctx context.Context, _ ma.Multiaddr, _ peer.ID) (transport.CapableConn, error) {
	proof, ok := dialProvenanceFromContext(ctx)
	if !ok || proof.Source == "" {
		return nil, errors.New("backend received untagged dial")
	}
	b.calls.Add(1)
	b.proofs = append(b.proofs, proof)
	return nil, ErrRejected
}

func TestNoDialWithoutIntroduction(t *testing.T) {
	remote := testIdentity(t)
	id := remote.PeerID()
	address := ma.StringCast("/ip4/127.0.0.1/tcp/1")
	info := peer.AddrInfo{ID: id, Addrs: []ma.Multiaddr{address}}
	g := &lanGater{}
	backend := &sourceCheckingTransport{}
	tcp := &dialLimitedTransport{Transport: backend, gater: g}
	quic := &dialLimitedTransport{Transport: backend, gater: g}
	if _, err := tcp.Dial(t.Context(), address, id); !errors.Is(err, ErrNoIntroduction) || backend.calls.Load() != 0 {
		t.Fatal("untagged I/O reached backend", err)
	}
	for _, source := range []string{dialExplicit, dialLANDiscovery} {
		revoke, err := g.authorize(t.Context(), info, source, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := quic.Dial(t.Context(), address, id); !errors.Is(err, ErrRejected) {
			t.Fatal(err)
		}
		revoke()
	}
	now := time.Now()
	r := addressbook.Record{PublicKey: remote.NostrPublicKey().Hex(), PeerID: id.String(), Addresses: []string{address.String() + "/p2p/" + id.String()}, Roles: []string{}, IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix()}
	wire, err := addressbook.Sign(t.Context(), remote, r, now)
	if err != nil {
		t.Fatal(err)
	}
	if release, err := g.authorize(t.Context(), info, dialSignedRecord, wire); !errors.Is(err, ErrNoIntroduction) {
		if release != nil {
			release()
		}
		t.Fatal("record bypassed persistent retry reservation", err)
	}
	receipt := reserveProvenanceRecord(t, wire, now)
	revoke, err := g.authorize(t.Context(), info, dialSignedRecord, wire, receipt)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tcp.Dial(t.Context(), address, id); !errors.Is(err, ErrRejected) {
		t.Fatal(err)
	}
	if got := backend.proofs[len(backend.proofs)-1]; got.Source != dialSignedRecord || len(got.RecordID) != 64 || got.PublicKey != r.PublicKey {
		t.Fatal("record provenance lost", got)
	}
	if _, err := quic.Dial(t.Context(), address, id); !errors.Is(err, ErrNoIntroduction) {
		t.Fatal("saved address retried within its reserved step", err)
	}
	if _, err := tcp.Dial(t.Context(), ma.StringCast("/ip4/127.0.0.1/tcp/2"), id); !errors.Is(err, ErrNoIntroduction) {
		t.Fatal("authorization widened to unsigned address", err)
	}
	revoke()
	if release, err := g.authorize(t.Context(), info, dialSignedRecord, wire, receipt); !errors.Is(err, ErrNoIntroduction) {
		if release != nil {
			release()
		}
		t.Fatal("one retry receipt authorized another source lease", err)
	}
	if _, err := tcp.Dial(t.Context(), address, id); !errors.Is(err, ErrNoIntroduction) {
		t.Fatal("revoked authority reused", err)
	}
	wire[len(wire)/2] ^= 1
	if release, err := g.authorize(t.Context(), info, dialSignedRecord, wire); err == nil {
		release()
		t.Fatal("corrupt signature created authority")
	}
	if backend.calls.Load() != 3 {
		t.Fatal("rejected work performed I/O", backend.calls.Load())
	}
}

func TestDialSourceCancellationAndExpiryCannotBuyRateCredits(t *testing.T) {
	remote := testIdentity(t)
	address := ma.StringCast("/ip4/127.0.0.1/tcp/1")
	info := peer.AddrInfo{ID: remote.PeerID(), Addrs: []ma.Multiaddr{address}}
	g := &lanGater{}
	backend := &sourceCheckingTransport{}
	dialer := &dialLimitedTransport{Transport: backend, gater: g}
	ctx, cancel := context.WithCancel(t.Context())
	revoke, err := g.authorize(ctx, info, dialExplicit, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer revoke()
	cancel()
	if _, err := dialer.Dial(t.Context(), address, info.ID); !errors.Is(err, ErrNoIntroduction) {
		t.Fatal("cancelled source accepted", err)
	}
	if backend.calls.Load() != 0 || g.allowedDials != 0 {
		t.Fatal("cancelled source spent I/O credits")
	}
}

func TestCurrentDeliveryPolicyIsCheckedAfterIntroduction(t *testing.T) {
	var allowed atomic.Bool
	allowed.Store(true)
	g := &lanGater{allowOutbound: allowed.Load}
	id := testIdentity(t).PeerID()
	address := ma.StringCast("/ip4/127.0.0.1/tcp/1")
	info := peer.AddrInfo{ID: id, Addrs: []ma.Multiaddr{address}}
	revoke, err := g.authorize(t.Context(), info, dialExplicit, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer revoke()
	backend := &sourceCheckingTransport{}
	dialer := &dialLimitedTransport{Transport: backend, gater: g}
	allowed.Store(false)
	if _, err := dialer.Dial(t.Context(), address, id); !errors.Is(err, ErrDialPolicy) {
		t.Fatal("old introduction bypassed changed delivery policy", err)
	}
	if backend.calls.Load() != 0 || g.allowedDials != 0 {
		t.Fatal("blocked policy spent transport credits")
	}
	if release, err := g.authorize(t.Context(), info, dialExplicit, nil); !errors.Is(err, ErrDialPolicy) {
		if release != nil {
			release()
		}
		t.Fatal("blocked policy created new authority", err)
	}
}

func TestSignedDialExpiresWhileWaitingWithoutTransportIO(t *testing.T) {
	remote := loopbackService(t, "tcp", nil)
	address := ma.StringCast("/ip4/127.0.0.1/tcp/1")
	info := peer.AddrInfo{ID: remote.opts.Identity.PeerID(), Addrs: []ma.Multiaddr{address}}
	now := time.Now()
	r := addressbook.Record{PublicKey: remote.opts.Identity.NostrPublicKey().Hex(), PeerID: info.ID.String(), Addresses: []string{address.String() + "/p2p/" + info.ID.String()}, Roles: []string{}, IssuedAt: now.Add(-time.Minute).Unix(), ExpiresAt: now.Add(3 * time.Second).Unix()}
	wire, err := addressbook.Sign(t.Context(), remote.opts.Identity, r, now)
	if err != nil {
		t.Fatal(err)
	}
	g := &lanGater{window: now.Add(10 * time.Second), dials: 8}
	backend := &sourceCheckingTransport{}
	dialer := &dialLimitedTransport{Transport: backend, gater: g}
	receipt := reserveProvenanceRecord(t, wire, now)
	revoke, err := g.authorize(t.Context(), info, dialSignedRecord, wire, receipt)
	if err != nil {
		t.Fatal(err)
	}
	defer revoke()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err := dialer.Dial(ctx, address, info.ID); err == nil {
		t.Fatal("expired authority performed I/O")
	}
	if backend.calls.Load() != 0 || g.allowedDials != 0 {
		t.Fatal("expiry bought transport credits")
	}
	if release, err := g.authorize(t.Context(), info, dialSignedRecord, wire); err == nil {
		release()
		t.Fatal("expired record granted a new source")
	}
}
