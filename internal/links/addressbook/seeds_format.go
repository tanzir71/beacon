package addressbook

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/identity"
)

// Seed bounds apply before SDK verification and do not change warm-book limits.
const (
	MaxSeedBundleBytes = 32768
	MaxSeedEntries     = 32
	MaxSeedSigners     = 8
	MaxSeedLists       = 8
	MaxSeedLifetime    = 30 * 24 * time.Hour
	seedDomain         = "beacon/seed-bundle/v1"
)

var (
	// ErrSeedBundle means a bounded canonical seed structure or proof failed.
	ErrSeedBundle = i18n.Errorf("seeds.errorBundle")
	// ErrSeedApproval means the user did not confirm this exact reviewed bundle.
	ErrSeedApproval = i18n.Errorf("seeds.errorApproval")
	// ErrSeedRollback preserves an approved list's issuance high-water.
	ErrSeedRollback = i18n.Errorf("seeds.errorRollback")
)

// SeedEntry is a curator introduction, not a subject-signed record or live role.
type SeedEntry struct {
	PublicKey     string   `json:"public_key"`
	PeerID        string   `json:"peer_id"`
	Addresses     []string `json:"addresses"`
	NetworkBucket string   `json:"network_bucket"`
	Roles         []string `json:"roles"`
	ReachScope    string   `json:"reach_scope,omitempty"`
}

// SeedManifest is the canonical content signed by every attached SDK proof.
type SeedManifest struct {
	Version           int            `json:"version"`
	ID                string         `json:"id"`
	Name              string         `json:"name"`
	IssuedAt          int64          `json:"issued_at"`
	ExpiresAt         int64          `json:"expires_at"`
	Entries           []SeedEntry    `json:"entries"`
	InternetEndpoints []string       `json:"internet_endpoints,omitempty"`
	ReachFrom         []string       `json:"reach_from,omitempty"`
	Resources         []SeedResource `json:"resources,omitempty"`
}

// SeedSignature is a detached Nostr event proof with fixed kind/domain/time.
type SeedSignature struct {
	PublicKey string `json:"public_key"`
	EventID   string `json:"event_id"`
	Signature string `json:"signature"`
}

// SeedBundle is JSON plus one or more complete SDK signatures.
type SeedBundle struct {
	Manifest   SeedManifest    `json:"manifest"`
	Signatures []SeedSignature `json:"signatures"`
}

// SeedSigner separates signature ownership evidence from human trust.
type SeedSigner struct {
	PublicKey string `json:"public_key"`
	Verified  bool   `json:"verified"`
}

// SeedReview is a non-mutating view of every signer and the exact review digest.
type SeedReview struct {
	Key               string         `json:"key"`
	Digest            string         `json:"digest"`
	ID                string         `json:"id"`
	Name              string         `json:"name"`
	IssuedAt          int64          `json:"issued_at"`
	ExpiresAt         int64          `json:"expires_at"`
	Entries           []SeedEntry    `json:"entries"`
	Signers           []SeedSigner   `json:"signers"`
	Valid             bool           `json:"valid"`
	Expired           bool           `json:"expired"`
	Future            bool           `json:"future"`
	InternetEndpoints []string       `json:"internet_endpoints,omitempty"`
	ReachFrom         []string       `json:"reach_from,omitempty"`
	Resources         []SeedResource `json:"resources,omitempty"`
}

func seedHash(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }

// Valid issuance is positive, so subtracting the small skew cannot overflow.
// time.Unix(issuedAt, 0).Sub(now) can wrap for otherwise valid int64 JSON values.
func seedInFuture(issuedAt int64, now time.Time) bool {
	return issuedAt-int64(FutureSkew/time.Second) > now.Unix()
}

func validSeedManifest(m SeedManifest) bool {
	if m.Version < 1 || m.Version > 4 || len(m.ID) < 1 || len(m.ID) > 64 || m.Name == "" || !validPetname(m.Name) || m.IssuedAt <= 0 || m.ExpiresAt <= m.IssuedAt || m.ExpiresAt-m.IssuedAt > int64(MaxSeedLifetime/time.Second) || len(m.Entries)+len(m.InternetEndpoints)+len(m.Resources) < 1 || len(m.Entries)+len(m.InternetEndpoints)+len(m.Resources) > MaxSeedEntries {
		return false
	}
	// Resource lists have a distinct version and cannot introduce peers/relays.
	// Earlier canonical manifests keep their exact encoding and authority.
	if m.Version == 4 {
		if len(m.Resources) == 0 || len(m.Entries) != 0 || len(m.InternetEndpoints) != 0 {
			return false
		}
	} else if len(m.Resources) != 0 {
		return false
	}
	for i, resource := range m.Resources {
		if !validSeedResource(resource) || i > 0 && resourceSeedKey(resource) <= resourceSeedKey(m.Resources[i-1]) {
			return false
		}
	}
	if m.Version == 1 && len(m.InternetEndpoints) != 0 || m.Version == 2 && (len(m.InternetEndpoints) == 0 || m.Entries == nil) {
		return false
	}
	if !validSeedReach(m) {
		return false
	}
	for index, endpoint := range m.InternetEndpoints {
		canonical, ok := canonicalInternetEndpoint(endpoint)
		if !ok || canonical != endpoint || index > 0 && endpoint <= m.InternetEndpoints[index-1] {
			return false
		}
	}
	for _, c := range m.ID {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '-', c == '_', c == '.':
		default:
			return false
		}
	}
	for i, e := range m.Entries {
		if i > 0 && e.PublicKey <= m.Entries[i-1].PublicKey {
			return false
		}
		if len(e.Roles) == 0 || validateRecord(Record{PublicKey: e.PublicKey, PeerID: e.PeerID, Addresses: e.Addresses, NetworkBucket: e.NetworkBucket, Roles: e.Roles, IssuedAt: 1, ExpiresAt: 2}) != nil {
			return false
		}
	}
	return true
}

func seedEvent(m SeedManifest, pub nostr.PubKey) (nostr.Event, error) {
	content, err := json.Marshal(m)
	if err != nil {
		return nostr.Event{}, ErrSeedBundle
	}
	return nostr.Event{PubKey: pub, Kind: 30078, CreatedAt: nostr.Timestamp(m.IssuedAt), Tags: nostr.Tags{{"d", seedDomain}}, Content: string(content)}, nil
}

// SignSeedManifest decodes bounded, unambiguous unsigned JSON before signing.
func SignSeedManifest(ctx context.Context, id *identity.Identity, wire []byte, now time.Time) ([]byte, error) {
	var manifest SeedManifest
	if err := strictSeedJSON(wire, &manifest); err != nil {
		return nil, err
	}
	return CreateSeedBundle(ctx, id, manifest, now)
}

// CreateSeedBundle signs curator introductions with the existing SDK identity.
// Sorting never changes caller-owned entry/address slices.
func CreateSeedBundle(ctx context.Context, id *identity.Identity, m SeedManifest, now time.Time) ([]byte, error) {
	if id == nil {
		return nil, ErrSeedBundle
	}
	m.Entries = slices.Clone(m.Entries)
	if m.Version >= 2 && m.Entries == nil {
		m.Entries = []SeedEntry{}
	}
	m.ReachFrom = slices.Clone(m.ReachFrom)
	slices.Sort(m.ReachFrom)
	m.InternetEndpoints = slices.Clone(m.InternetEndpoints)
	for index, endpoint := range m.InternetEndpoints {
		canonical, ok := canonicalInternetEndpoint(endpoint)
		if !ok {
			return nil, ErrSeedBundle
		}
		m.InternetEndpoints[index] = canonical
	}
	slices.Sort(m.InternetEndpoints)
	m.Resources = slices.Clone(m.Resources)
	for i, resource := range m.Resources {
		var ok bool
		resource.URL, ok = canonicalResourceURL(resource.URL)
		if !ok {
			return nil, ErrSeedBundle
		}
		if resource.ReleasePrefix != "" {
			resource.ReleasePrefix, ok = canonicalResourceURL(resource.ReleasePrefix)
			if !ok {
				return nil, ErrSeedBundle
			}
		}
		resource.Redirects = slices.Clone(resource.Redirects)
		for j, destination := range resource.Redirects {
			resource.Redirects[j], ok = canonicalResourceURL(destination)
			if !ok {
				return nil, ErrSeedBundle
			}
		}
		slices.Sort(resource.Redirects)
		m.Resources[i] = resource
	}
	slices.SortFunc(m.Resources, func(a, b SeedResource) int { return strings.Compare(resourceSeedKey(a), resourceSeedKey(b)) })
	for i := range m.Entries {
		m.Entries[i].Addresses = slices.Clone(m.Entries[i].Addresses)
		slices.Sort(m.Entries[i].Addresses)
		m.Entries[i].Roles = slices.Clone(m.Entries[i].Roles)
		slices.Sort(m.Entries[i].Roles)
	}
	slices.SortFunc(m.Entries, func(a, b SeedEntry) int { return strings.Compare(a.PublicKey, b.PublicKey) })
	if !validSeedManifest(m) || now.Unix() >= m.ExpiresAt || seedInFuture(m.IssuedAt, now) {
		return nil, ErrSeedBundle
	}
	bundle := SeedBundle{Manifest: m, Signatures: []SeedSignature{}}
	return addSeedSignature(ctx, id, bundle)
}

// CosignSeedBundle adds a proof only to a completely verified current bundle.
func CosignSeedBundle(ctx context.Context, id *identity.Identity, wire []byte, now time.Time) ([]byte, error) {
	bundle, review, err := decodeSeedBundle(wire, now)
	if err != nil || !review.Valid || id == nil {
		return nil, ErrSeedBundle
	}
	for _, proof := range bundle.Signatures {
		if proof.PublicKey == id.NostrPublicKey().Hex() {
			return json.Marshal(bundle)
		}
	}
	return addSeedSignature(ctx, id, bundle)
}

func addSeedSignature(ctx context.Context, id *identity.Identity, bundle SeedBundle) ([]byte, error) {
	if len(bundle.Signatures) >= MaxSeedSigners {
		return nil, ErrSeedBundle
	}
	event, err := seedEvent(bundle.Manifest, id.NostrPublicKey())
	if err != nil {
		return nil, err
	}
	if err := id.Signer().SignEvent(ctx, &event); err != nil {
		return nil, err
	}
	bundle.Signatures = append(bundle.Signatures, SeedSignature{PublicKey: event.PubKey.Hex(), EventID: event.ID.Hex(), Signature: hex.EncodeToString(event.Sig[:])})
	slices.SortFunc(bundle.Signatures, func(a, b SeedSignature) int { return strings.Compare(a.PublicKey, b.PublicKey) })
	wire, err := json.Marshal(bundle)
	if err != nil || len(wire) > MaxSeedBundleBytes {
		return nil, ErrSeedBundle
	}
	return wire, nil
}

// ReviewSeedBundle validates all proofs without file, store, resolver or network I/O.
// A structurally valid expired/bad-signature list still reports each proof's state.
func ReviewSeedBundle(wire []byte, now time.Time) (SeedReview, error) {
	_, review, err := decodeSeedBundle(wire, now)
	return review, err
}

func decodeSeedBundle(wire []byte, now time.Time) (SeedBundle, SeedReview, error) {
	var bundle SeedBundle
	if strictSeedJSON(wire, &bundle) != nil || !validSeedManifest(bundle.Manifest) || len(bundle.Signatures) < 1 || len(bundle.Signatures) > MaxSeedSigners {
		return bundle, SeedReview{}, ErrSeedBundle
	}
	m := bundle.Manifest
	review := SeedReview{ID: m.ID, Name: m.Name, IssuedAt: m.IssuedAt, ExpiresAt: m.ExpiresAt, Entries: m.Entries, Signers: []SeedSigner{}, Valid: true, Expired: now.Unix() >= m.ExpiresAt, Future: seedInFuture(m.IssuedAt, now), InternetEndpoints: m.InternetEndpoints, ReachFrom: m.ReachFrom}
	review.Resources = m.Resources
	keys := make([]string, 0, len(bundle.Signatures))
	for i, proof := range bundle.Signatures {
		if len(proof.PublicKey) != 64 || len(proof.EventID) != 64 || len(proof.Signature) != 128 || i > 0 && proof.PublicKey <= bundle.Signatures[i-1].PublicKey {
			return bundle, SeedReview{}, ErrSeedBundle
		}
		verified := false
		pub, err := nostr.PubKeyFromHex(proof.PublicKey)
		id, errID := hex.DecodeString(proof.EventID)
		sig, errSig := hex.DecodeString(proof.Signature)
		if err == nil && errID == nil && errSig == nil && pub.Hex() == proof.PublicKey && hex.EncodeToString(id) == proof.EventID && hex.EncodeToString(sig) == proof.Signature {
			event, err := seedEvent(m, pub)
			if err == nil {
				copy(event.ID[:], id)
				copy(event.Sig[:], sig)
				verified = event.ID == event.GetID() && event.VerifySignature()
			}
		}
		review.Signers = append(review.Signers, SeedSigner{PublicKey: proof.PublicKey, Verified: verified})
		review.Valid = review.Valid && verified
		keys = append(keys, proof.PublicKey)
	}
	review.Valid = review.Valid && !review.Expired && !review.Future
	canonical, err := json.Marshal(bundle)
	if err != nil {
		return bundle, SeedReview{}, ErrSeedBundle
	}
	review.Digest = seedHash(canonical)
	identity, err := json.Marshal(struct {
		Domain  string   `json:"domain"`
		ID      string   `json:"id"`
		Signers []string `json:"signers"`
	}{seedDomain, m.ID, keys})
	if err != nil {
		return bundle, SeedReview{}, ErrSeedBundle
	}
	review.Key = seedHash(identity)
	return bundle, review, nil
}

func strictSeedJSON(wire []byte, out any) error {
	return strictJSONBounded(wire, out, MaxSeedBundleBytes)
}

func strictJSONBounded(wire []byte, out any, limit int) error {
	if len(wire) == 0 || len(wire) > limit || !utf8.Valid(wire) {
		return ErrSeedBundle
	}
	walk := json.NewDecoder(bytes.NewReader(wire))
	if seedJSONValue(walk, 0) != nil {
		return ErrSeedBundle
	}
	var tail any
	if walk.Decode(&tail) != io.EOF {
		return ErrSeedBundle
	}
	decoder := json.NewDecoder(bytes.NewReader(wire))
	decoder.DisallowUnknownFields()
	if decoder.Decode(out) != nil {
		return ErrSeedBundle
	}
	canonical, err := json.Marshal(out)
	if err != nil {
		return ErrSeedBundle
	}
	normalize := func(data []byte) ([]byte, error) {
		d := json.NewDecoder(bytes.NewReader(data))
		d.UseNumber()
		var value any
		if err := d.Decode(&value); err != nil {
			return nil, err
		}
		return json.Marshal(value)
	}
	a, err := normalize(wire)
	if err != nil {
		return ErrSeedBundle
	}
	b, err := normalize(canonical)
	if err != nil || !bytes.Equal(a, b) {
		return ErrSeedBundle
	}
	return nil
}

func seedJSONValue(d *json.Decoder, depth int) error {
	if depth > 16 {
		return ErrSeedBundle
	}
	token, err := d.Token()
	if err != nil {
		return err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := make(map[string]bool)
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return err
			}
			name, ok := key.(string)
			if !ok || seen[name] {
				return ErrSeedBundle
			}
			seen[name] = true
			if err := seedJSONValue(d, depth+1); err != nil {
				return err
			}
		}
	case '[':
		for d.More() {
			if err := seedJSONValue(d, depth+1); err != nil {
				return err
			}
		}
	default:
		return ErrSeedBundle
	}
	end, err := d.Token()
	if err != nil || delim == '{' && end != json.Delim('}') || delim == '[' && end != json.Delim(']') {
		return ErrSeedBundle
	}
	return nil
}
