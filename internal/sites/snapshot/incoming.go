package snapshot

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/sites/scanner"
)

const maxIncomingPlain = 2*MaxManifestBytes + 2048
const maxIncomingCipher = 4 * (maxIncomingPlain + 512)

// Incoming is encrypted partial manifest progress, not a verified saved copy.
// The signed ID/total came from an admitted host; Verify is still mandatory.
type Incoming struct {
	Peer  string `json:"peer"`
	Slug  string `json:"slug"`
	ID    string `json:"id"`
	Total int    `json:"total"`
	Data  []byte `json:"data"`
}
type PendingSite struct {
	Peer     string `json:"peer"`
	Slug     string `json:"slug"`
	ID       string `json:"id"`
	Received int    `json:"received"`
	Total    int    `json:"total"`
}

func incomingKey(peer, slug string) string { return Hash([]byte(peer + "/" + slug)) }

func (s *Store) decodeIncoming(ctx context.Context, key string, size int, payload string) (Incoming, error) {
	var record Incoming
	if !ValidHash(key) || size < 0 || size > MaxManifestBytes {
		return record, ErrInvalid
	}
	plain, err := s.unseal(ctx, "incoming", key, payload, maxIncomingPlain)
	if err != nil {
		return record, err
	}
	if json.Unmarshal(plain, &record) != nil {
		return record, ErrInvalid
	}
	canonical, err := json.Marshal(record)
	if err != nil || !bytes.Equal(canonical, plain) || !ValidHash(record.Peer) || !ValidHash(record.ID) || record.Slug == "" || len(record.Slug) > 512 || scanner.Slug(record.Slug) != record.Slug || record.Total < 1 || record.Total > MaxManifestBytes || len(record.Data) != size || size > record.Total || incomingKey(record.Peer, record.Slug) != key {
		return record, ErrInvalid
	}
	return record, nil
}
func (s *Store) incoming(ctx context.Context, reader storeReader, peer, slug string) (Incoming, error) {
	var size int
	var payload string
	key := incomingKey(peer, slug)
	err := reader.QueryRowContext(ctx, "SELECT size,CASE WHEN length(payload)<=? THEN payload ELSE '' END FROM incoming WHERE key=?", maxIncomingCipher, key).Scan(&size, &payload)
	if errors.Is(err, sql.ErrNoRows) {
		return Incoming{}, ErrMissing
	}
	if err != nil {
		return Incoming{}, err
	}
	return s.decodeIncoming(ctx, key, size, payload)
}
func (s *Store) StartIncoming(ctx context.Context, peer, slug, id string, total int) (Incoming, error) {
	if !ValidHash(peer) || !ValidHash(id) || slug == "" || len(slug) > 512 || scanner.Slug(slug) != slug || total < 1 || total > MaxManifestBytes {
		return Incoming{}, ErrInvalid
	}
	ctx, release, err := s.enter(ctx)
	if err != nil {
		return Incoming{}, err
	}
	defer release()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Incoming{}, err
	}
	defer func() { _ = tx.Rollback() }()
	old, err := s.incoming(ctx, tx, peer, slug)
	if err == nil && old.ID == id && old.Total == total {
		return old, nil
	}
	if err != nil && !errors.Is(err, ErrMissing) {
		return Incoming{}, err
	}
	if errors.Is(err, ErrMissing) {
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM incoming").Scan(&count); err != nil {
			return Incoming{}, err
		}
		if count >= policy.MaxPeers {
			return Incoming{}, ErrInvalid
		}
	}
	if err := s.capacity(ctx, tx, 0, 0, -int64(len(old.Data))); err != nil {
		return Incoming{}, err
	}
	record := Incoming{Peer: peer, Slug: slug, ID: id, Total: total, Data: []byte{}}
	encoded, err := json.Marshal(record)
	if err != nil {
		return Incoming{}, err
	}
	payload, err := s.seal(ctx, "incoming", incomingKey(peer, slug), encoded)
	if err != nil {
		return Incoming{}, err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO incoming VALUES(?,?,?) ON CONFLICT(key) DO UPDATE SET size=excluded.size,payload=excluded.payload", incomingKey(peer, slug), 0, payload); err != nil {
		return Incoming{}, err
	}
	if err := tx.Commit(); err != nil {
		return Incoming{}, err
	}
	return record, nil
}
func (s *Store) AppendIncoming(ctx context.Context, peer, slug, id string, offset int, data []byte) (Incoming, error) {
	if offset < 0 || len(data) < 1 || len(data) > ChunkBytes {
		return Incoming{}, ErrInvalid
	}
	ctx, release, err := s.enter(ctx)
	if err != nil {
		return Incoming{}, err
	}
	defer release()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Incoming{}, err
	}
	defer func() { _ = tx.Rollback() }()
	record, err := s.incoming(ctx, tx, peer, slug)
	if err != nil {
		return Incoming{}, err
	}
	if record.ID != id || offset != len(record.Data) || len(data) > record.Total-offset {
		return Incoming{}, ErrInvalid
	}
	if err := s.capacity(ctx, tx, 0, 0, int64(len(data))); err != nil {
		return Incoming{}, err
	}
	record.Data = append(record.Data, data...)
	encoded, err := json.Marshal(record)
	if err != nil {
		return Incoming{}, err
	}
	payload, err := s.seal(ctx, "incoming", incomingKey(peer, slug), encoded)
	if err != nil {
		return Incoming{}, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE incoming SET size=?,payload=? WHERE key=?", len(record.Data), payload, incomingKey(peer, slug)); err != nil {
		return Incoming{}, err
	}
	if err := tx.Commit(); err != nil {
		return Incoming{}, err
	}
	return record, nil
}
func (s *Store) PromoteIncoming(ctx context.Context, peer, slug string) (SavedSite, error) {
	ctx, release, err := s.enter(ctx)
	if err != nil {
		return SavedSite{}, err
	}
	defer release()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return SavedSite{}, err
	}
	defer func() { _ = tx.Rollback() }()
	staged, err := s.incoming(ctx, tx, peer, slug)
	if err != nil {
		return SavedSite{}, err
	}
	if len(staged.Data) != staged.Total {
		return SavedSite{}, ErrMissing
	}
	proof, err := Verify(staged.Data, peer, slug)
	if err != nil || proof.ID != staged.ID {
		return SavedSite{}, ErrInvalid
	}
	old, _, existingErr := s.manifest(ctx, tx, proof.ID)
	if existingErr != nil && !errors.Is(existingErr, ErrMissing) {
		return SavedSite{}, existingErr
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM incoming WHERE key=?", incomingKey(peer, slug)); err != nil {
		return SavedSite{}, err
	}
	if errors.Is(existingErr, ErrMissing) {
		if err := s.capacity(ctx, tx, 1, 0, int64(len(proof.Wire))); err != nil {
			return SavedSite{}, err
		}
		encoded, err := json.Marshal(storedManifest{Peer: peer, Slug: slug, Wire: proof.Wire})
		if err != nil {
			return SavedSite{}, err
		}
		payload, err := s.seal(ctx, "manifest", proof.ID, encoded)
		if err != nil {
			return SavedSite{}, err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO manifests VALUES(?,?,?)", proof.ID, len(proof.Wire), payload); err != nil {
			return SavedSite{}, err
		}
	} else if !bytes.Equal(old.Wire, proof.Wire) {
		return SavedSite{}, ErrInvalid
	}
	if err := tx.Commit(); err != nil {
		return SavedSite{}, err
	}
	return savedSite(proof, old.Complete), nil
}

type incomingReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func (s *Store) incomingList(ctx context.Context, reader incomingReader) ([]PendingSite, error) {
	rows, err := reader.QueryContext(ctx, "SELECT CASE WHEN length(key)=64 THEN key ELSE '' END,size,CASE WHEN length(payload)<=? THEN payload ELSE '' END FROM incoming LIMIT ?", maxIncomingCipher, policy.MaxPeers+1)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	result := []PendingSite{}
	for rows.Next() {
		if len(result) >= policy.MaxPeers {
			return nil, ErrInvalid
		}
		var key, payload string
		var size int
		if err := rows.Scan(&key, &size, &payload); err != nil {
			return nil, err
		}
		record, err := s.decodeIncoming(ctx, key, size, payload)
		if err != nil {
			return nil, err
		}
		result = append(result, PendingSite{record.Peer, record.Slug, record.ID, len(record.Data), record.Total})
	}
	return result, rows.Err()
}
func (s *Store) Pending(ctx context.Context) ([]PendingSite, error) {
	ctx, release, err := s.enter(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return s.incomingList(ctx, s.db)
}

func (s *Store) DiscardIncoming(ctx context.Context, peer, slug string) error {
	ctx, release, err := s.enter(ctx)
	if err != nil {
		return err
	}
	defer release()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := s.incoming(ctx, tx, peer, slug); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM incoming WHERE key=?", incomingKey(peer, slug)); err != nil {
		return err
	}
	return tx.Commit()
}
