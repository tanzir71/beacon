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

	"github.com/tanzir71/beacon/internal/i18n"
)

const seedApprovalMarker = "beacon/seed-list/approval/v1:"
const maxDialStates = MaxRecords + MaxSeedLists*MaxSeedEntries

// ErrSeedFull preserves the small approved-list storage bound, including disabled lists.
var ErrSeedFull = i18n.Errorf("seeds.errorFull")

// ErrRetryFull refuses new targets once the bounded retry history is full.
// Existing targets keep their history; list renewal cannot erase backoff.
var ErrRetryFull = i18n.Errorf("seeds.errorRetryFull")

// SeedSummary combines independently verified signer evidence with local state.
// Included material can remain uninstalled and grants no introduction authority.
type SeedSummary struct {
	SeedReview
	Enabled    bool  `json:"enabled"`
	ApprovedAt int64 `json:"approved_at"`
	Included   bool  `json:"included,omitempty"`
	Installed  bool  `json:"installed"`
}
type seedStored struct {
	Bundle     SeedBundle `json:"bundle"`
	Enabled    bool       `json:"enabled"`
	ApprovedAt int64      `json:"approved_at"`
}
type storedSeed struct {
	key    string
	state  seedStored
	review SeedReview
	wire   []byte
}
type seedEpoch struct {
	ctx    context.Context
	cancel context.CancelFunc
}

// SeedRoute is an approved curator introduction. Its origin and live approval
// token are opaque; changing exported entry fields cannot widen that authority.
type SeedRoute struct {
	Entry     SeedEntry
	ListKey   string
	Digest    string
	ExpiresAt int64
	wire      []byte
	epoch     *seedEpoch
	reach     *SeedReachAuthority
}

func cloneSeedEntry(e SeedEntry) SeedEntry {
	e.Addresses = slices.Clone(e.Addresses)
	e.Roles = slices.Clone(e.Roles)
	return e
}

func (b *Book) decodeSeedState(ctx context.Context, key, payload string) (storedSeed, error) {
	if len(payload) > maxCipher {
		return storedSeed{}, ErrStore
	}
	plain, err := b.id.Signer().Decrypt(ctx, payload, b.id.NostrPublicKey())
	if err != nil || !strings.HasPrefix(plain, seedApprovalMarker) {
		return storedSeed{}, ErrStore
	}
	var state seedStored
	if strictJSONBounded([]byte(strings.TrimPrefix(plain, seedApprovalMarker)), &state, MaxSeedBundleBytes+1024) != nil || state.ApprovedAt <= 0 {
		return storedSeed{}, ErrStore
	}
	wire, err := json.Marshal(state.Bundle)
	if err != nil {
		return storedSeed{}, ErrStore
	}
	_, review, err := decodeSeedBundle(wire, time.Unix(state.ApprovedAt, 0))
	if err != nil || !review.Valid || review.Key != key {
		return storedSeed{}, ErrStore
	}
	return storedSeed{key: key, state: state, review: review, wire: wire}, nil
}

func (b *Book) readSeedLists(ctx context.Context, reader recordReader) ([]storedSeed, error) {
	rows, err := reader.QueryContext(ctx, "SELECT list_key,payload FROM seed_lists ORDER BY list_key LIMIT ?", MaxSeedLists+1)
	if err != nil {
		return nil, storeError(err)
	}
	defer func() { _ = rows.Close() }()
	var result []storedSeed
	for rows.Next() {
		var key, payload string
		if err := rows.Scan(&key, &payload); err != nil {
			return nil, storeError(err)
		}
		if len(result) >= MaxSeedLists {
			return nil, ErrStore
		}
		state, err := b.decodeSeedState(ctx, key, payload)
		if err != nil {
			return nil, err
		}
		result = append(result, state)
	}
	return result, storeError(rows.Err())
}

func (b *Book) loadSeed(ctx context.Context, tx *sql.Tx, key string) (storedSeed, bool, error) {
	var payload string
	err := tx.QueryRowContext(ctx, "SELECT payload FROM seed_lists WHERE list_key=?", key).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return storedSeed{}, false, nil
	}
	if err != nil {
		return storedSeed{}, false, storeError(err)
	}
	state, err := b.decodeSeedState(ctx, key, payload)
	return state, true, err
}

func (b *Book) saveSeed(ctx context.Context, tx *sql.Tx, key string, state seedStored) error {
	data, err := json.Marshal(state)
	if err != nil || len(data) > MaxSeedBundleBytes+1024 {
		return ErrSeedBundle
	}
	payload, err := b.id.Signer().Encrypt(ctx, seedApprovalMarker+string(data), b.id.NostrPublicKey())
	if err != nil {
		return storeError(err)
	}
	if len(payload) > maxCipher {
		return ErrSeedBundle
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO seed_lists(list_key,payload) VALUES(?,?) ON CONFLICT(list_key) DO UPDATE SET payload=excluded.payload`, key, payload)
	return storeError(err)
}

func (b *Book) seedSummary(seed storedSeed, now time.Time) (SeedSummary, error) {
	review, err := ReviewSeedBundle(seed.wire, now)
	if err != nil {
		return SeedSummary{}, ErrStore
	}
	return SeedSummary{SeedReview: review, Enabled: seed.state.Enabled, ApprovedAt: seed.state.ApprovedAt, Installed: true}, nil
}

func (b *Book) replaceSeedEpoch(key string, enabled bool) *seedEpoch {
	if b.seedEpochs == nil {
		b.seedEpochs = make(map[string]*seedEpoch)
	}
	if old := b.seedEpochs[key]; old != nil {
		old.cancel()
		delete(b.seedEpochs, key)
	}
	if !enabled {
		return nil
	}
	ctx, cancel := context.WithCancel(b.lifetime)
	epoch := &seedEpoch{ctx: ctx, cancel: cancel}
	b.seedEpochs[key] = epoch
	return epoch
}

// Shared current-approval check after each purpose has verified its exact signed
// resource. It neither grants transport policy nor performs public I/O.
func (b *Book) authorizeSeedReviewFor(ctx, lifetime context.Context, review SeedReview, epoch *seedEpoch, now time.Time) (context.Context, context.CancelFunc, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return nil, nil, ErrClosed
	}
	if b.seedEpochs[review.Key] != epoch || epoch.ctx.Err() != nil {
		return nil, nil, ErrSeedApproval
	}
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, storeError(err)
	}
	defer func() { _ = tx.Rollback() }()
	current, exists, err := b.loadSeed(ctx, tx, review.Key)
	if err != nil {
		return nil, nil, err
	}
	if !exists || !current.state.Enabled || current.review.Digest != review.Digest {
		return nil, nil, ErrSeedApproval
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, storeError(err)
	}
	lease, cancel := context.WithTimeout(lifetime, time.Unix(review.ExpiresAt, 0).Sub(now))
	stop := context.AfterFunc(epoch.ctx, cancel)
	return lease, func() { stop(); cancel() }, nil
}

// ImportSeedBundle approves only the exact fully verified review. List identity
// includes its signer set; a different signer cannot overwrite an approved list.
func (b *Book) ImportSeedBundle(ctx context.Context, wire []byte, digest string, now time.Time) (SeedSummary, error) {
	return b.importSeedBundle(ctx, wire, digest, "", "", nil, now)
}

// ReplaceInternetSeedBundle commits the reviewed owner edit and source revocation
// in one transaction. fallback is compiled public material supplied by the root,
// for a bundled list that was not installed. It never overrides a stored source.
func (b *Book) ReplaceInternetSeedBundle(ctx context.Context, wire []byte, digest, sourceKey, sourceDigest string, fallback []byte, now time.Time) (SeedSummary, error) {
	if len(sourceKey) != 64 || len(sourceDigest) != 64 {
		return SeedSummary{}, ErrSeedApproval
	}
	return b.importSeedBundle(ctx, wire, digest, sourceKey, sourceDigest, fallback, now)
}

func (b *Book) importSeedBundle(ctx context.Context, wire []byte, digest, sourceKey, sourceDigest string, fallback []byte, now time.Time) (SeedSummary, error) {
	bundle, review, err := decodeSeedBundle(wire, now)
	if err != nil {
		return SeedSummary{}, err
	}
	if !review.Valid || review.Digest != digest {
		return SeedSummary{}, ErrSeedApproval
	}
	if now.Unix() <= 0 {
		return SeedSummary{}, ErrSeedApproval
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return SeedSummary{}, ErrClosed
	}
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return SeedSummary{}, storeError(err)
	}
	defer func() { _ = tx.Rollback() }()
	var source storedSeed
	var sourceExists bool
	if sourceKey != "" {
		source, sourceExists, err = b.loadSeed(ctx, tx, sourceKey)
		if err != nil {
			return SeedSummary{}, err
		}
		if !sourceExists {
			source.state.Bundle, source.review, err = decodeSeedBundle(fallback, now)
			if err != nil || source.review.Key != sourceKey {
				return SeedSummary{}, ErrSeedApproval
			}
		}
		owner := b.id.NostrPublicKey().Hex()
		if source.review.Digest != sourceDigest || !internetOnly(source.state.Bundle, source.review) || !internetOnly(bundle, review) || len(review.Signers) != 1 || review.Signers[0].PublicKey != owner || review.ID != internetEditID(source.review, owner) || review.Name != source.review.Name {
			return SeedSummary{}, ErrSeedApproval
		}
	}
	previous, exists, err := b.loadSeed(ctx, tx, review.Key)
	if err != nil {
		return SeedSummary{}, err
	}
	if exists {
		old, candidate := previous.state.Bundle.Manifest, bundle.Manifest
		if candidate.IssuedAt < old.IssuedAt {
			return SeedSummary{}, ErrSeedRollback
		}
		if candidate.IssuedAt == old.IssuedAt {
			a, _ := json.Marshal(old)
			z, _ := json.Marshal(candidate)
			if !bytes.Equal(a, z) {
				return SeedSummary{}, ErrSeedRollback
			}
		}
	} else {
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM seed_lists").Scan(&count); err != nil {
			return SeedSummary{}, storeError(err)
		}
		if count >= MaxSeedLists {
			return SeedSummary{}, ErrSeedFull
		}
	}
	state := seedStored{Bundle: bundle, Enabled: true, ApprovedAt: now.Unix()}
	if sourceExists && sourceKey != review.Key {
		source.state.Enabled = false
		if err := b.saveSeed(ctx, tx, sourceKey, source.state); err != nil {
			return SeedSummary{}, err
		}
	}
	if err := b.saveSeed(ctx, tx, review.Key, state); err != nil {
		return SeedSummary{}, err
	}
	if err := tx.Commit(); err != nil {
		return SeedSummary{}, storeError(err)
	}
	b.replaceSeedEpoch(review.Key, true)
	if sourceExists && sourceKey != review.Key {
		b.replaceSeedEpoch(sourceKey, false)
	}
	return SeedSummary{SeedReview: review, Enabled: true, ApprovedAt: state.ApprovedAt, Installed: true}, nil
}

// SeedBundles returns approvals without network I/O. Expired lists remain visible.
func (b *Book) SeedBundles(ctx context.Context, now time.Time) ([]SeedSummary, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return nil, ErrClosed
	}
	stored, err := b.readSeedLists(ctx, b.db)
	if err != nil {
		return nil, err
	}
	result := make([]SeedSummary, 0, len(stored))
	for _, seed := range stored {
		summary, err := b.seedSummary(seed, now)
		if err != nil {
			return nil, err
		}
		result = append(result, summary)
	}
	return result, nil
}

// SetSeedEnabled retains the list/high-water while revoking outstanding leases.
func (b *Book) SetSeedEnabled(ctx context.Context, key string, enabled bool, now time.Time) (SeedSummary, error) {
	if len(key) != 64 {
		return SeedSummary{}, ErrSeedApproval
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return SeedSummary{}, ErrClosed
	}
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return SeedSummary{}, storeError(err)
	}
	defer func() { _ = tx.Rollback() }()
	seed, exists, err := b.loadSeed(ctx, tx, key)
	if err != nil {
		return SeedSummary{}, err
	}
	if !exists {
		return SeedSummary{}, ErrSeedApproval
	}
	summary, err := b.seedSummary(seed, now)
	if err != nil {
		return SeedSummary{}, err
	}
	if enabled && !summary.Valid {
		return SeedSummary{}, ErrSeedApproval
	}
	seed.state.Enabled = enabled
	if err := b.saveSeed(ctx, tx, key, seed.state); err != nil {
		return SeedSummary{}, err
	}
	if err := tx.Commit(); err != nil {
		return SeedSummary{}, storeError(err)
	}
	b.replaceSeedEpoch(key, enabled)
	summary.Enabled = enabled
	return summary, nil
}

// ExportSeedBundle preserves the complete signatures, including for an expired list.
func (b *Book) ExportSeedBundle(ctx context.Context, key string) ([]byte, error) {
	if len(key) != 64 {
		return nil, ErrSeedApproval
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return nil, ErrClosed
	}
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, storeError(err)
	}
	defer func() { _ = tx.Rollback() }()
	seed, exists, err := b.loadSeed(ctx, tx, key)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrSeedApproval
	}
	return bytes.Clone(seed.wire), nil
}

// SeedRoutes exposes only enabled, currently verified curator introductions.
func (b *Book) SeedRoutes(ctx context.Context, now time.Time) ([]SeedRoute, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return nil, ErrClosed
	}
	stored, err := b.readSeedLists(ctx, b.db)
	if err != nil {
		return nil, err
	}
	var result []SeedRoute
	for _, seed := range stored {
		review, err := ReviewSeedBundle(seed.wire, now)
		if err != nil {
			return nil, ErrStore
		}
		if !seed.state.Enabled || !review.Valid {
			continue
		}
		epoch := b.seedEpochs[seed.key]
		if epoch == nil || epoch.ctx.Err() != nil {
			epoch = b.replaceSeedEpoch(seed.key, true)
		}
		reach := newSeedReachAuthority(review, epoch)
		for _, entry := range review.Entries {
			result = append(result, SeedRoute{Entry: cloneSeedEntry(entry), ListKey: seed.key, Digest: review.Digest, ExpiresAt: review.ExpiresAt, wire: bytes.Clone(seed.wire), epoch: epoch, reach: reach})
		}
	}
	slices.SortFunc(result, func(a, b SeedRoute) int {
		if c := strings.Compare(a.Entry.PublicKey, b.Entry.PublicKey); c != 0 {
			return c
		}
		return strings.Compare(a.ListKey, b.ListKey)
	})
	return result, nil
}

// ReserveSeedDial requires the exact live approved list and uses the same durable
// per-computer retry ledger as subject-signed address records.
func (b *Book) ReserveSeedDial(ctx context.Context, route SeedRoute, now time.Time) (*DialReservation, error) {
	if route.epoch == nil || route.epoch.ctx.Err() != nil {
		return nil, ErrSeedApproval
	}
	bundle, review, err := decodeSeedBundle(route.wire, now)
	if err != nil || !review.Valid || review.Key != route.ListKey || review.Digest != route.Digest || review.ExpiresAt != route.ExpiresAt {
		return nil, ErrSeedApproval
	}
	found := false
	entryJSON, _ := json.Marshal(route.Entry)
	for _, entry := range bundle.Manifest.Entries {
		raw, _ := json.Marshal(entry)
		if bytes.Equal(raw, entryJSON) {
			found = true
			break
		}
	}
	if !found {
		return nil, ErrSeedApproval
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return nil, ErrClosed
	}
	if route.epoch != b.seedEpochs[route.ListKey] || route.epoch.ctx.Err() != nil {
		return nil, ErrSeedApproval
	}
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, storeError(err)
	}
	defer func() { _ = tx.Rollback() }()
	current, exists, err := b.loadSeed(ctx, tx, route.ListKey)
	if err != nil {
		return nil, err
	}
	if !exists || !current.state.Enabled || current.review.Digest != route.Digest {
		return nil, ErrSeedApproval
	}
	reservation, err := b.reserveDialState(ctx, tx, route.Entry.PublicKey, route.Digest, now, true)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, storeError(err)
	}
	if reservation.Granted() {
		copyRoute := route
		copyRoute.Entry = cloneSeedEntry(route.Entry)
		reservation.seed = &copyRoute
	}
	return reservation, nil
}

// SeedAuthority rechecks all signatures, expiry and live approval at the transport
// boundary. It cannot be fabricated through the exported entry fields.
func (r *DialReservation) SeedAuthority(now time.Time) (SeedRoute, error) {
	if !r.Granted() || r.seed == nil || r.seed.epoch.ctx.Err() != nil {
		return SeedRoute{}, ErrSeedApproval
	}
	_, review, err := decodeSeedBundle(r.seed.wire, now)
	if err != nil || !review.Valid || !r.Matches(r.seed.Entry.PublicKey, review.Digest) || review.Key != r.seed.ListKey {
		return SeedRoute{}, ErrSeedApproval
	}
	result := *r.seed
	result.Entry = cloneSeedEntry(result.Entry)
	result.ExpiresAt = review.ExpiresAt
	return result, nil
}

// SeedContext cancels when its approval changes, is disabled, or its book closes.
func (r *DialReservation) SeedContext() context.Context {
	if r != nil && r.seed != nil {
		return r.seed.epoch.ctx
	}
	return nil
}
