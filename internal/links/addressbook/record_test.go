package addressbook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/identity"
)

var recordTime = time.Unix(1806000000, 0).UTC()

func testIdentity(t *testing.T) *identity.Identity {
	t.Helper()
	id, err := identity.Open(filepath.Join(t.TempDir(), "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func testRecord(id *identity.Identity, now time.Time) Record {
	return Record{
		PublicKey: id.NostrPublicKey().Hex(), PeerID: id.PeerID().String(),
		Addresses:     []string{"/ip4/192.168.1.8/tcp/4001/p2p/" + id.PeerID().String()},
		NetworkBucket: "local-campus", Roles: []string{"mailbox", "relay"},
		IssuedAt: now.Unix(), ExpiresAt: now.Add(12 * time.Hour).Unix(),
	}
}

func signedRecord(t *testing.T, id *identity.Identity, r Record) []byte {
	t.Helper()
	b, err := Sign(context.Background(), id, r, time.Unix(r.IssuedAt, 0))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// resign deliberately bypasses Sign's semantic checks to model a hostile owner.
func resign(t *testing.T, id *identity.Identity, r Record, change func(*nostr.Event)) []byte {
	t.Helper()
	content, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	event := nostr.Event{Kind: 30078, CreatedAt: nostr.Timestamp(r.IssuedAt), Tags: nostr.Tags{{"d", "beacon/peer-record/v1"}}, Content: string(content)}
	if change != nil {
		change(&event)
	}
	if err := id.Signer().SignEvent(context.Background(), &event); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRecordSignatureIdentityAndExpiry(t *testing.T) {
	id := testIdentity(t)
	r := testRecord(id, recordTime)
	b := signedRecord(t, id, r)
	got, err := Verify(b, recordTime)
	if err != nil || got.PublicKey != r.PublicKey || got.PeerID != r.PeerID || !slices.Equal(got.Addresses, r.Addresses) {
		t.Fatalf("verified record = %+v, %v", got, err)
	}
	if _, err := Verify(b, time.Unix(r.ExpiresAt, 0)); !errors.Is(err, ErrExpired) {
		t.Fatalf("expiry boundary accepted: %v", err)
	}
	var event nostr.Event
	if err := json.Unmarshal(b, &event); err != nil {
		t.Fatal(err)
	}
	event.Content = strings.ReplaceAll(event.Content, "4001", "4999")
	tampered, _ := json.Marshal(event)
	if _, err := Verify(tampered, recordTime); !errors.Is(err, ErrRecord) {
		t.Fatalf("changed content accepted: %v", err)
	}
	event.ID = event.GetID() // A canonical ID alone does not prove a signature.
	tampered, _ = json.Marshal(event)
	if _, err := Verify(tampered, recordTime); !errors.Is(err, ErrRecord) {
		t.Fatalf("forged signature accepted: %v", err)
	}
}

func TestCorrectlySignedInvalidRecordsAreRejected(t *testing.T) {
	id, other := testIdentity(t), testIdentity(t)
	cases := map[string]func(*Record){
		"other peer":            func(r *Record) { r.PeerID = other.PeerID().String() },
		"other event key":       func(r *Record) { r.PublicKey = other.NostrPublicKey().Hex() },
		"address identity":      func(r *Record) { r.Addresses[0] = "/ip4/192.168.1.8/tcp/4001/p2p/" + other.PeerID().String() },
		"duplicate address":     func(r *Record) { r.Addresses = append(r.Addresses, r.Addresses[0]) },
		"too many addresses":    func(r *Record) { r.Addresses = make([]string, MaxAddresses+1) },
		"missing address":       func(r *Record) { r.Addresses = nil },
		"unspecified ip":        func(r *Record) { r.Addresses[0] = "/ip4/0.0.0.0/tcp/4001/p2p/" + r.PeerID },
		"multicast ip":          func(r *Record) { r.Addresses[0] = "/ip6/ff02::1/tcp/4001/p2p/" + r.PeerID },
		"zero port":             func(r *Record) { r.Addresses[0] = "/ip4/192.168.1.8/tcp/0/p2p/" + r.PeerID },
		"unsupported transport": func(r *Record) { r.Addresses[0] = "/ip4/192.168.1.8/udp/4001/p2p/" + r.PeerID },
		"unbounded bucket":      func(r *Record) { r.NetworkBucket = strings.Repeat("a", 65) },
		"control bucket":        func(r *Record) { r.NetworkBucket = "campus\nforeign" },
		"unknown role":          func(r *Record) { r.Roles = []string{"bootstrap"} },
		"duplicate role":        func(r *Record) { r.Roles = []string{"relay", "relay"} },
		"future":                func(r *Record) { r.IssuedAt = recordTime.Add(FutureSkew + time.Second).Unix() },
		"zero time":             func(r *Record) { r.IssuedAt = 0 },
		"inverted expiry":       func(r *Record) { r.ExpiresAt = r.IssuedAt },
		"lifetime":              func(r *Record) { r.ExpiresAt = r.IssuedAt + int64(MaxLifetime/time.Second) + 1 },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			r := testRecord(id, recordTime)
			change(&r)
			if _, err := Verify(resign(t, id, r, nil), recordTime); !errors.Is(err, ErrRecord) {
				t.Fatalf("correct signature bypassed validation: %v", err)
			}
		})
	}
	for name, change := range map[string]func(*nostr.Event){
		"domain":                func(e *nostr.Event) { e.Tags[0][1] = "beacon/offline-bundle/v1" },
		"kind":                  func(e *nostr.Event) { e.Kind = 1 },
		"extra tag":             func(e *nostr.Event) { e.Tags = append(e.Tags, nostr.Tag{"p", id.NostrPublicKey().Hex()}) },
		"timestamp":             func(e *nostr.Event) { e.CreatedAt++ },
		"unknown content field": func(e *nostr.Event) { e.Content = strings.TrimSuffix(e.Content, "}") + `,"extra":true}` },
		"duplicate content field": func(e *nostr.Event) {
			e.Content = strings.TrimSuffix(e.Content, "}") + `,"peer_id":"` + id.PeerID().String() + `"}`
		},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Verify(resign(t, id, testRecord(id, recordTime), change), recordTime); !errors.Is(err, ErrRecord) {
				t.Fatalf("invalid envelope accepted: %v", err)
			}
		})
	}
	if _, err := Verify(bytes.Repeat([]byte("a"), MaxRecordBytes+1), recordTime); !errors.Is(err, ErrRecord) {
		t.Fatalf("unbounded input accepted: %v", err)
	}
}

func TestSignedDirectAndRelayedAddressesDoNotResolveOrDial(t *testing.T) {
	id, relay := testIdentity(t), testIdentity(t)
	r := testRecord(id, recordTime)
	r.Addresses = []string{
		"/dns4/does-not-exist.invalid/tcp/443/p2p/" + relay.PeerID().String() + "/p2p-circuit/p2p/" + id.PeerID().String(),
		"/ip6/2001:db8::8/udp/4001/quic-v1/p2p/" + id.PeerID().String(),
	}
	before := slices.Clone(r.Addresses)
	b := signedRecord(t, id, r)
	if !slices.Equal(r.Addresses, before) {
		t.Fatal("Sign changed caller addresses")
	}
	got, err := Verify(b, recordTime)
	if err != nil || len(got.Addresses) != 2 {
		t.Fatalf("direct/relay address parse = %+v, %v", got, err)
	}
	// Signature verification is pure parsing, including this deliberately
	// unresolvable host; it supplies no resolver, host or dial capability.
}

func TestRecordEnvelopeRejectsAmbiguousOrUnsignedFields(t *testing.T) {
	id := testIdentity(t)
	wire := signedRecord(t, id, testRecord(id, recordTime))
	for name, candidate := range map[string][]byte{
		"unsigned outer field":  []byte(strings.TrimSuffix(string(wire), "}") + `,"display_name":"trusted"}`),
		"duplicate outer field": []byte(strings.TrimSuffix(string(wire), "}") + `,"kind":30078}`),
		"trailing object":       []byte(string(wire) + `{}`),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Verify(candidate, recordTime); !errors.Is(err, ErrRecord) {
				t.Fatalf("ambiguous envelope accepted: %v", err)
			}
		})
	}
}

func FuzzVerifyRecord(f *testing.F) {
	id, err := identity.Open(filepath.Join(f.TempDir(), "identity.key"))
	if err != nil {
		f.Fatal(err)
	}
	wire, err := Sign(context.Background(), id, testRecord(id, recordTime), recordTime)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(wire)
	f.Add([]byte(`{}`))
	f.Add([]byte(`{"kind":30078,"tags":[["d","beacon/peer-record/v1"]]}`))
	f.Add([]byte{0xff, 0x00})
	f.Fuzz(func(_ *testing.T, wire []byte) {
		_, _ = Verify(wire, recordTime)
	})
}
