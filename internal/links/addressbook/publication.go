package addressbook

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
)

const publicationMarker = "beacon/address-book/local/v1:"

type localPublication struct {
	PublishedAt int64           `json:"published_at"`
	Event       json.RawMessage `json:"event"`
}

// PublishLocal returns the current signed self record, republishing on listener
// change or at six hours. Its persisted issue-time high-water survives restart,
// including two changes within one clock second. No names or roles are inferred.
func (b *Book) PublishLocal(ctx context.Context, addresses []string, now time.Time) ([]byte, bool, error) {
	return b.PublishLocalRoles(ctx, addresses, nil, now)
}

// PublishLocalRoles publishes the actual current Run's implemented roles. It
// does not enable them; the transport owner supplies its explicit session grant.
// The ordinary entry point always withdraws any role retained from a former Run.
func (b *Book) PublishLocalRoles(ctx context.Context, addresses, roles []string, now time.Time) ([]byte, bool, error) {
	if len(addresses) == 0 || len(addresses) > policy.MaxPublicAddresses || now.UnixMilli() <= 0 || !validPublishedRoles(roles) {
		return nil, false, ErrRecord
	}
	addresses = slices.Clone(addresses)
	roles = slices.Clone(roles)
	slices.Sort(addresses)
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return nil, false, ErrClosed
	}
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, storeError(err)
	}
	defer func() { _ = tx.Rollback() }()
	previous, published, exists, err := b.loadLocalPublication(ctx, tx)
	if err != nil {
		return nil, false, err
	}
	issued := now.Unix()
	if exists {
		if validAt(previous.record, now) == nil && slices.Equal(previous.record.Addresses, addresses) && slices.Equal(previous.record.Roles, roles) && now.Sub(time.UnixMilli(published)) >= 0 && now.Sub(time.UnixMilli(published)) < time.Duration(policy.Exchange().PublishSeconds)*time.Second {
			return bytes.Clone(previous.wire), false, nil
		}
		issued = max(issued, previous.record.IssuedAt+1)
	}
	r := Record{PublicKey: b.id.NostrPublicKey().Hex(), PeerID: b.id.PeerID().String(), Addresses: addresses, Roles: roles, IssuedAt: issued, ExpiresAt: issued + int64(MaxLifetime/time.Second)}
	wire, err := Sign(ctx, b.id, r, now)
	if err != nil {
		return nil, false, err
	}
	encoded, err := json.Marshal(localPublication{PublishedAt: now.UnixMilli(), Event: wire})
	if err != nil {
		return nil, false, ErrStore
	}
	payload, err := b.id.Signer().Encrypt(ctx, publicationMarker+string(encoded), b.id.NostrPublicKey())
	if err != nil {
		return nil, false, storeError(err)
	}
	if len(payload) > maxCipher {
		return nil, false, ErrStore
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO local_record(singleton,payload) VALUES(1,?) ON CONFLICT(singleton) DO UPDATE SET payload=excluded.payload`, payload); err != nil {
		return nil, false, storeError(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, false, storeError(err)
	}
	return wire, true, nil
}

func validPublishedRoles(roles []string) bool {
	if len(roles) > 4 {
		return false
	}
	for i, role := range roles {
		if role != "rendezvous" && role != "observation" && role != "relay" && role != "mailbox" || i > 0 && role <= roles[i-1] {
			return false
		}
	}
	return true
}

func (b *Book) loadLocalPublication(ctx context.Context, tx *sql.Tx) (verifiedRecord, int64, bool, error) {
	var payload string
	err := tx.QueryRowContext(ctx, "SELECT payload FROM local_record WHERE singleton=1").Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return verifiedRecord{}, 0, false, nil
	}
	if err != nil {
		return verifiedRecord{}, 0, false, storeError(err)
	}
	if len(payload) > maxCipher {
		return verifiedRecord{}, 0, false, ErrStore
	}
	plain, err := b.id.Signer().Decrypt(ctx, payload, b.id.NostrPublicKey())
	if err != nil || !strings.HasPrefix(plain, publicationMarker) {
		return verifiedRecord{}, 0, false, ErrStore
	}
	encoded := []byte(strings.TrimPrefix(plain, publicationMarker))
	var stored localPublication
	if json.Unmarshal(encoded, &stored) != nil || stored.PublishedAt <= 0 {
		return verifiedRecord{}, 0, false, ErrStore
	}
	canonical, err := json.Marshal(stored)
	if err != nil || !bytes.Equal(encoded, canonical) {
		return verifiedRecord{}, 0, false, ErrStore
	}
	v, err := decodeRecord(stored.Event)
	if err != nil || v.record.PublicKey != b.id.NostrPublicKey().Hex() || v.record.PeerID != b.id.PeerID().String() || !validPublishedRoles(v.record.Roles) || v.record.NetworkBucket != "" || v.record.ExpiresAt-v.record.IssuedAt != int64(MaxLifetime/time.Second) {
		return verifiedRecord{}, 0, false, ErrStore
	}
	return v, stored.PublishedAt, true, nil
}
