package addressbook

import (
	"bytes"
	"context"
	"encoding/json"
	"time"

	"github.com/tanzir71/beacon/internal/identity"
)

// ReviewBundledInternetSeeds verifies the compiled publisher pins and complete
// SDK proofs, including when the public document has expired. The empty document
// is an explicit development placeholder, never an approved introduction.
func ReviewBundledInternetSeeds(document []byte, now time.Time) ([]byte, SeedReview, error) {
	var packaged struct {
		Version int             `json:"version"`
		Signers []string        `json:"signers"`
		Bundle  json.RawMessage `json:"bundle"`
	}
	if strictJSONBounded(document, &packaged, MaxSeedBundleBytes+1024) != nil || packaged.Version != 1 {
		return nil, SeedReview{}, ErrSeedBundle
	}
	if bytes.Equal(packaged.Bundle, []byte("null")) && len(packaged.Signers) == 0 {
		return nil, SeedReview{}, nil
	}
	bundle, review, err := decodeSeedBundle(packaged.Bundle, now)
	if err != nil || !internetOnly(bundle, review) || review.ID != "beacon-default-internet" || len(review.InternetEndpoints) < 3 || len(review.InternetEndpoints) > 5 || len(packaged.Signers) != len(review.Signers) {
		return nil, SeedReview{}, ErrSeedBundle
	}
	for index, signer := range review.Signers {
		if packaged.Signers[index] != signer.PublicKey {
			return nil, SeedReview{}, ErrSeedBundle
		}
	}
	return bytes.Clone(packaged.Bundle), review, nil
}

func internetOnly(bundle SeedBundle, review SeedReview) bool {
	if bundle.Manifest.Version != 2 || len(review.Entries) != 0 || len(review.Resources) != 0 || len(review.ReachFrom) != 0 || len(review.InternetEndpoints) == 0 || len(review.Signers) == 0 {
		return false
	}
	for _, signer := range review.Signers {
		if !signer.Verified {
			return false
		}
	}
	return true
}

func internetEditID(source SeedReview, owner string) string {
	if len(source.Signers) == 1 && source.Signers[0].PublicKey == owner {
		return source.ID
	}
	return "local-" + source.Key[:58]
}

// EditInternetSeedBundle prepares an owner-signed replacement for review. It
// changes no approval, allows explicit renewal of expired internet-only lists,
// and never claims the original curator signed the edited endpoints.
func EditInternetSeedBundle(ctx context.Context, id *identity.Identity, source []byte, endpoints []string, now time.Time) ([]byte, error) {
	bundle, review, err := decodeSeedBundle(source, now)
	if err != nil || id == nil || !internetOnly(bundle, review) || len(endpoints) == 0 || len(endpoints) > MaxSeedEntries {
		return nil, ErrSeedBundle
	}
	listID := internetEditID(review, id.NostrPublicKey().Hex())
	if listID == review.ID && now.Unix() <= review.IssuedAt {
		return nil, ErrSeedRollback
	}
	return CreateSeedBundle(ctx, id, SeedManifest{
		Version: 2, ID: listID, Name: review.Name, IssuedAt: now.Unix(),
		ExpiresAt: now.Add(MaxSeedLifetime).Unix(), Entries: []SeedEntry{}, InternetEndpoints: endpoints,
	}, now)
}

// InstallBundledInternetSeeds is startup-only and idempotent. Existing owner
// internet lists (even disabled/expired) suppress a new publisher introduction.
// A newer compiled revision preserves a matching list's disabled choice. Expired
// or future material stays available for review without disrupting LAN startup.
func (b *Book) InstallBundledInternetSeeds(ctx context.Context, wire []byte, now time.Time) error {
	bundle, review, err := decodeSeedBundle(wire, now)
	if err != nil || !internetOnly(bundle, review) {
		return ErrSeedBundle
	}
	if !review.Valid || now.Unix() <= 0 {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return ErrClosed
	}
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return storeError(err)
	}
	defer func() { _ = tx.Rollback() }()
	stored, err := b.readSeedLists(ctx, tx)
	if err != nil {
		return err
	}
	var matching *storedSeed
	hasInternet := false
	for index := range stored {
		seed := &stored[index]
		hasInternet = hasInternet || len(seed.review.InternetEndpoints) != 0
		if seed.key == review.Key {
			matching = seed
		}
	}
	enabled := true
	if matching != nil {
		if bundle.Manifest.IssuedAt <= matching.state.Bundle.Manifest.IssuedAt {
			return nil
		}
		enabled = matching.state.Enabled
	} else if hasInternet || len(stored) >= MaxSeedLists {
		return nil
	}
	if err := b.saveSeed(ctx, tx, review.Key, seedStored{Bundle: bundle, Enabled: enabled, ApprovedAt: now.Unix()}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return storeError(err)
	}
	b.replaceSeedEpoch(review.Key, enabled)
	return nil
}
