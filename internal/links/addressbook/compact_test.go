package addressbook

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestCompactRecordRestoresTheExactExistingSignedEvent(t *testing.T) {
	id := testIdentity(t)
	for _, endpoint := range []string{"/ip4/192.168.1.7/tcp/4001", "/ip4/192.168.1.7/udp/4001/quic-v1", "/ip6/2001:db8::7/tcp/65535", "/ip6/2001:db8::7/udp/65535/quic-v1"} {
		t.Run(endpoint, func(t *testing.T) {
			r := testRecord(id, recordTime)
			r.Roles = []string{}
			r.NetworkBucket = ""
			r.ExpiresAt = r.IssuedAt + int64(MaxLifetime/time.Second)
			r.Addresses = []string{endpoint + "/p2p/" + r.PeerID}
			wire := signedRecord(t, id, r)
			before := bytes.Clone(wire)
			packed, err := PackCompact(wire, recordTime)
			if err != nil || len(packed) > MaxCompactBytes {
				t.Fatal("pack", len(packed), err)
			}
			restored, err := ExpandCompact(packed, recordTime)
			if err != nil || !bytes.Equal(restored, wire) || !bytes.Equal(wire, before) {
				t.Fatal("signature/event bytes changed", err)
			}
			if _, err := ExpandCompact(packed, time.Unix(r.ExpiresAt, 0)); !errors.Is(err, ErrExpired) {
				t.Fatal("expired compact record accepted", err)
			}
			for _, position := range []int{0, 1, 2, 6, len(packed) - 1} {
				bad := bytes.Clone(packed)
				bad[position] ^= 0x80
				if _, err := ExpandCompact(bad, recordTime); err == nil {
					t.Fatalf("changed signed field accepted at %d", position)
				}
			}
		})
	}
}

func TestCompactRecordNeverDropsSignedFields(t *testing.T) {
	id := testIdentity(t)
	for name, change := range map[string]func(*Record){
		"roles":              func(r *Record) { r.Roles = []string{"relay"} },
		"bucket":             func(r *Record) { r.NetworkBucket = "campus" },
		"multiple addresses": func(r *Record) { r.Addresses = append(r.Addresses, strings.Replace(r.Addresses[0], "4001", "4002", 1)) },
		"different lifetime": func(r *Record) { r.ExpiresAt-- },
		"dns":                func(r *Record) { r.Addresses = []string{"/dns4/example.invalid/tcp/4001/p2p/" + r.PeerID} },
	} {
		t.Run(name, func(t *testing.T) {
			r := testRecord(id, recordTime)
			r.Roles = []string{}
			r.NetworkBucket = ""
			r.ExpiresAt = r.IssuedAt + int64(MaxLifetime/time.Second)
			change(&r)
			if _, err := PackCompact(signedRecord(t, id, r), recordTime); err == nil {
				t.Fatal("unsupported signed fields silently dropped")
			}
		})
	}
}

func TestCompactRecordPreservesBothCompressedKeyParities(t *testing.T) {
	seen := map[byte]bool{}
	for range 32 {
		id := testIdentity(t)
		raw, err := id.Libp2pPrivateKey().GetPublic().Raw()
		if err != nil {
			t.Fatal(err)
		}
		if seen[raw[0]] {
			continue
		}
		r := testRecord(id, recordTime)
		r.Roles = []string{}
		r.NetworkBucket = ""
		r.ExpiresAt = r.IssuedAt + int64(MaxLifetime/time.Second)
		wire := signedRecord(t, id, r)
		packed, err := PackCompact(wire, recordTime)
		if err != nil {
			t.Fatal(err)
		}
		expanded, err := ExpandCompact(packed, recordTime)
		if err != nil || !bytes.Equal(expanded, wire) {
			t.Fatal("lost original compressed peer identity", err)
		}
		seen[raw[0]] = true
		if seen[2] && seen[3] {
			return
		}
	}
	t.Fatal("did not exercise both key parities")
}
