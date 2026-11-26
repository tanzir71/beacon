// Package addressbook validates signed, expiring peer records and stores them
// locally. It owns no network, resolver, scheduler or human-verification state.
package addressbook

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"fiatjaf.com/nostr"
	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcec/v2/schnorr"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/identity"
)

// Bounds apply before signature validation and limit the retained address book.
const (
	MaxRecords     = 500
	MaxAddresses   = 8
	MaxRecordBytes = 16384
	MaxLifetime    = 24 * time.Hour
	FutureSkew     = 5 * time.Minute
	recordDomain   = "beacon/peer-record/v1"
	maxAddressSize = 512
)

var (
	// ErrRecord means signature, identity binding, structure or bounds failed.
	ErrRecord = i18n.Errorf("contacts.errorInvalidRecord")
	// ErrExpired means a correctly signed record has reached its expiry time.
	ErrExpired = i18n.Errorf("contacts.errorExpiredRecord")
)

// Record is a signed self-description, never proof of human verification or
// permission to dial. NetworkBucket is an opaque issuer claim, not reach evidence.
// Addresses include their terminal /p2p identity; relay paths include both peers.
type Record struct {
	PublicKey     string   `json:"public_key"`
	PeerID        string   `json:"peer_id"`
	Addresses     []string `json:"addresses"`
	NetworkBucket string   `json:"network_bucket"`
	Roles         []string `json:"roles"`
	IssuedAt      int64    `json:"issued_at"`
	ExpiresAt     int64    `json:"expires_at"`
}

type verifiedRecord struct {
	record Record
	event  nostr.Event
	wire   []byte
}

// Sign signs a bounded self-record using the installation's existing SDK signer.
// Input keys must identify this installation. Sorting never changes caller data.
func Sign(ctx context.Context, id *identity.Identity, record Record, now time.Time) ([]byte, error) {
	if id == nil || record.PublicKey != id.NostrPublicKey().Hex() || record.PeerID != id.PeerID().String() {
		return nil, ErrRecord
	}
	record.Addresses = slices.Clone(record.Addresses)
	record.Roles = append([]string{}, record.Roles...)
	slices.Sort(record.Addresses)
	slices.Sort(record.Roles)
	if err := validateRecord(record); err != nil {
		return nil, err
	}
	if err := validAt(record, now); err != nil {
		return nil, err
	}
	content, err := json.Marshal(record)
	if err != nil {
		return nil, err
	}
	event := nostr.Event{Kind: 30078, CreatedAt: nostr.Timestamp(record.IssuedAt), Tags: nostr.Tags{{"d", recordDomain}}, Content: string(content)}
	if err := id.Signer().SignEvent(ctx, &event); err != nil {
		return nil, err
	}
	wire, err := json.Marshal(event)
	if err != nil {
		return nil, err
	}
	if len(wire) > MaxRecordBytes {
		return nil, ErrRecord
	}
	return wire, nil
}

// Verify checks the canonical ID, SDK signature, key binding, semantics and time.
// This performs no I/O, including for signed DNS and relay addresses.
func Verify(wire []byte, now time.Time) (Record, error) {
	v, err := decodeRecord(wire)
	if err != nil {
		return Record{}, err
	}
	if err := validAt(v.record, now); err != nil {
		return Record{}, err
	}
	return v.record, nil
}

func decodeRecord(wire []byte) (verifiedRecord, error) {
	var event nostr.Event
	if len(wire) == 0 || len(wire) > MaxRecordBytes || !validEventFields(wire) || json.Unmarshal(wire, &event) != nil ||
		event.Kind != 30078 || len(event.Tags) != 1 || len(event.Tags[0]) != 2 ||
		event.Tags[0][0] != "d" || event.Tags[0][1] != recordDomain ||
		event.ID != event.GetID() || !event.VerifySignature() {
		return verifiedRecord{}, ErrRecord
	}
	var record Record
	if json.Unmarshal([]byte(event.Content), &record) != nil || validateRecord(record) != nil ||
		record.PublicKey != event.PubKey.Hex() || record.IssuedAt != int64(event.CreatedAt) {
		return verifiedRecord{}, ErrRecord
	}
	// Exact canonical content excludes unknown/duplicate fields, null sets and
	// alternate interpretations of the signed application payload.
	content, err := json.Marshal(record)
	if err != nil || string(content) != event.Content {
		return verifiedRecord{}, ErrRecord
	}
	canonical, err := json.Marshal(event)
	if err != nil {
		return verifiedRecord{}, ErrRecord
	}
	return verifiedRecord{record: record, event: event, wire: canonical}, nil
}

func validEventFields(wire []byte) bool {
	decoder := json.NewDecoder(bytes.NewReader(wire))
	start, err := decoder.Token()
	if err != nil || start != json.Delim('{') {
		return false
	}
	seen := make(map[string]bool, 7)
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return false
		}
		name, ok := token.(string)
		if !ok || seen[name] || !slices.Contains([]string{"id", "pubkey", "created_at", "kind", "tags", "content", "sig"}, name) {
			return false
		}
		seen[name] = true
		var value json.RawMessage
		if decoder.Decode(&value) != nil {
			return false
		}
	}
	end, err := decoder.Token()
	if err != nil || end != json.Delim('}') || len(seen) != 7 {
		return false
	}
	_, err = decoder.Token()
	return errors.Is(err, io.EOF)
}

func validAt(record Record, now time.Time) error {
	if record.IssuedAt > now.Add(FutureSkew).Unix() {
		return ErrRecord
	}
	if record.ExpiresAt <= now.Unix() {
		return ErrExpired
	}
	return nil
}

func validateRecord(r Record) error {
	if len(r.PublicKey) != 64 || len(r.PeerID) > 128 || len(r.Addresses) == 0 || len(r.Addresses) > MaxAddresses ||
		r.Roles == nil || len(r.Roles) > 4 || len(r.NetworkBucket) > 64 || r.IssuedAt <= 0 ||
		r.ExpiresAt <= r.IssuedAt || r.ExpiresAt-r.IssuedAt > int64(MaxLifetime/time.Second) {
		return ErrRecord
	}
	id, err := peer.Decode(r.PeerID)
	if err != nil || id.String() != r.PeerID || !matchesKey(id, r.PublicKey) {
		return ErrRecord
	}
	for _, c := range r.NetworkBucket {
		if !asciiLetterOrDigit(c) && c != '-' && c != '_' && c != '.' {
			return ErrRecord
		}
	}
	for i, role := range r.Roles {
		if !slices.Contains([]string{"mailbox", "observation", "relay", "rendezvous"}, role) || i > 0 && role <= r.Roles[i-1] {
			return ErrRecord
		}
	}
	for i, addr := range r.Addresses {
		if i > 0 && addr <= r.Addresses[i-1] || !validAddress(addr, id) {
			return ErrRecord
		}
	}
	return nil
}

func matchesKey(id peer.ID, public string) bool {
	key, err := id.ExtractPublicKey()
	if err != nil || key.Type() != crypto.Secp256k1 {
		return false
	}
	raw, err := key.Raw()
	if err != nil {
		return false
	}
	pub, err := btcec.ParsePubKey(raw)
	return err == nil && public == hex.EncodeToString(schnorr.SerializePubKey(pub))
}

func validAddress(text string, subject peer.ID) bool {
	if len(text) == 0 || len(text) > maxAddressSize {
		return false
	}
	addr, err := ma.NewMultiaddr(text)
	if err != nil || addr.String() != text {
		return false
	}
	var parts []ma.Component
	ma.ForEach(addr, func(c ma.Component) bool { parts = append(parts, c); return true })
	if len(parts) < 3 || !validHost(parts[0]) {
		return false
	}
	port, err := strconv.Atoi(parts[1].Value())
	if err != nil || port <= 0 || port > 65535 {
		return false
	}
	next := 2
	switch parts[1].Protocol().Code {
	case ma.P_TCP:
	case ma.P_UDP:
		if len(parts) < 4 || parts[2].Protocol().Code != ma.P_QUIC_V1 {
			return false
		}
		next++
	default:
		return false
	}
	if len(parts) == next+3 { // endpoint /p2p/relay /p2p-circuit /p2p/subject
		if parts[next].Protocol().Code != ma.P_P2P || parts[next+1].Protocol().Code != ma.P_CIRCUIT {
			return false
		}
		relay, err := peer.Decode(parts[next].Value())
		if err != nil || relay.String() != parts[next].Value() || relay == subject {
			return false
		}
		next += 2
	}
	return len(parts) == next+1 && parts[next].Protocol().Code == ma.P_P2P && parts[next].Value() == subject.String()
}

func validHost(c ma.Component) bool {
	switch c.Protocol().Code {
	case ma.P_IP4, ma.P_IP6:
		ip, err := netip.ParseAddr(c.Value())
		return err == nil && !ip.IsUnspecified() && !ip.IsMulticast() && !ip.Is4In6()
	case ma.P_DNS, ma.P_DNS4, ma.P_DNS6:
		if len(c.Value()) > 253 {
			return false
		}
		for _, label := range strings.Split(c.Value(), ".") {
			if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
				return false
			}
			for _, ch := range label {
				if !asciiLetterOrDigit(ch) && ch != '-' {
					return false
				}
			}
		}
		return true
	default:
		return false
	}
}

func asciiLetterOrDigit(c rune) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9'
}

func newer(candidate, current verifiedRecord) bool {
	return candidate.record.IssuedAt > current.record.IssuedAt ||
		candidate.record.IssuedAt == current.record.IssuedAt && bytes.Compare(candidate.event.ID[:], current.event.ID[:]) < 0
}
