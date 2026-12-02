package addressbook

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"time"
)

// MaxOfflineBytes derives from the existing record/count ceilings, with bounded
// JSON framing. It does not increase the number or size of retained records.
const MaxOfflineBytes = MaxRecords*(MaxRecordBytes+128) + 1024

type offlineRecord struct {
	Record json.RawMessage `json:"record"`
	Saved  bool            `json:"saved"`
}

type offlineBook struct {
	Version int             `json:"version"`
	Records []offlineRecord `json:"records"`
}

// OfflineMergeResult counts committed changes only. Saved means an explicit
// contact choice; it never transfers a human comparison or a local petname.
type OfflineMergeResult struct {
	Records  int `json:"records"`
	Contacts int `json:"contacts"`
}

// ExportOffline returns all retained signed records and saved-contact choices
// from one snapshot. Expired authentic records remain contact history, never
// live route evidence. Names, verification, approvals and dial state stay local.
// The caller must protect these private bytes with the encrypted bundle API.
func (b *Book) ExportOffline(ctx context.Context) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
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
	records, err := b.readAll(ctx, tx)
	if err != nil {
		return nil, err
	}
	contacts, err := b.readContacts(ctx, tx)
	if err != nil {
		return nil, err
	}
	saved := make(map[string]bool, len(contacts))
	for _, contact := range contacts {
		saved[contact.Record.PublicKey] = true
	}
	snapshot := offlineBook{Version: 1, Records: make([]offlineRecord, 0, len(records))}
	for _, record := range records {
		snapshot.Records = append(snapshot.Records, offlineRecord{Record: record.wire, Saved: saved[record.record.PublicKey]})
	}
	wire, err := json.Marshal(snapshot)
	if err != nil || len(wire) > MaxOfflineBytes {
		return nil, ErrStore
	}
	if err := tx.Commit(); err != nil {
		return nil, storeError(err)
	}
	return wire, nil
}

// MergeOffline authenticates the complete bounded transfer before committing
// any changes. Explicit offline import may retain expired identity history;
// future claims still fail and Records/routing admission withhold expired
// addresses. ExchangePage callers retain their existing current-validity check.
// New saved contacts are unverified and unnamed; existing local choices, names,
// comparisons, newer records and routing preferences are never overwritten.
func (b *Book) MergeOffline(ctx context.Context, wire []byte, now time.Time) (OfflineMergeResult, error) {
	var zero OfflineMergeResult
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	snapshot, records, err := decodeOfflineBook(ctx, wire, now)
	if err != nil {
		return zero, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return zero, ErrClosed
	}
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return zero, storeError(err)
	}
	defer func() { _ = tx.Rollback() }()
	var count int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM records").Scan(&count); err != nil {
		return zero, storeError(err)
	}
	if count > b.limit {
		return zero, ErrStore
	}
	var result OfflineMergeResult
	var changedPeers []string
	for index, candidate := range records {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if candidate.record.PublicKey == b.id.NostrPublicKey().Hex() {
			continue // A transfer cannot replace this installation's self identity.
		}
		changed, err := b.mergeOfflineRecord(ctx, tx, candidate, &count)
		if err != nil {
			return zero, err
		}
		if changed {
			result.Records++
			changedPeers = append(changedPeers, candidate.record.PublicKey)
		}
		if snapshot.Records[index].Saved {
			details, exists, err := b.loadDetails(ctx, tx, candidate.record.PublicKey)
			if err != nil {
				return zero, err
			}
			if !exists {
				if err := b.saveDetails(ctx, tx, details); err != nil {
					return zero, err
				}
				result.Contacts++
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return zero, storeError(err)
	}
	for _, public := range changedPeers {
		b.revokePeer(public)
	}
	return result, nil
}

func decodeOfflineBook(ctx context.Context, wire []byte, now time.Time) (offlineBook, []verifiedRecord, error) {
	var snapshot offlineBook
	if len(wire) == 0 || len(wire) > MaxOfflineBytes || now.Unix() <= 0 {
		return snapshot, nil, ErrRecord
	}
	// Consume the closed envelope and bound the array before allocation, rather
	// than unmarshalling an input-selected number of structs and checking later.
	decoder := json.NewDecoder(bytes.NewReader(wire))
	nextIs := func(want any) bool {
		token, err := decoder.Token()
		return err == nil && token == want
	}
	if !nextIs(json.Delim('{')) || !nextIs("version") || decoder.Decode(&snapshot.Version) != nil || snapshot.Version != 1 || !nextIs("records") || !nextIs(json.Delim('[')) {
		return snapshot, nil, ErrRecord
	}
	snapshot.Records = make([]offlineRecord, 0)
	for decoder.More() {
		if err := ctx.Err(); err != nil {
			return snapshot, nil, err
		}
		if len(snapshot.Records) >= MaxRecords {
			return snapshot, nil, ErrRecord
		}
		var item offlineRecord
		if decoder.Decode(&item) != nil || len(item.Record) == 0 || len(item.Record) > MaxRecordBytes {
			return snapshot, nil, ErrRecord
		}
		snapshot.Records = append(snapshot.Records, item)
	}
	if !nextIs(json.Delim(']')) || !nextIs(json.Delim('}')) {
		return snapshot, nil, ErrRecord
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return snapshot, nil, ErrRecord
	}
	canonical, err := json.Marshal(snapshot)
	if err != nil || !bytes.Equal(wire, canonical) {
		return snapshot, nil, ErrRecord // Reject unknown, duplicate and ambiguous fields.
	}
	records := make([]verifiedRecord, 0, len(snapshot.Records))
	previous := ""
	for _, item := range snapshot.Records {
		if err := ctx.Err(); err != nil {
			return snapshot, nil, err
		}
		candidate, err := decodeRecord(item.Record)
		if err != nil || candidate.record.PublicKey <= previous || candidate.record.IssuedAt > now.Add(FutureSkew).Unix() {
			return snapshot, nil, ErrRecord
		}
		previous = candidate.record.PublicKey
		records = append(records, candidate)
	}
	return snapshot, records, nil
}

func (b *Book) mergeOfflineRecord(ctx context.Context, tx *sql.Tx, candidate verifiedRecord, count *int) (bool, error) {
	var payload string
	err := tx.QueryRowContext(ctx, "SELECT payload FROM records WHERE public_key=?", candidate.record.PublicKey).Scan(&payload)
	switch {
	case err == nil:
		current, err := b.decrypt(ctx, candidate.record.PublicKey, payload)
		if err != nil {
			return false, err
		}
		if !newer(candidate, current) {
			return false, nil
		}
	case errors.Is(err, sql.ErrNoRows):
		if *count >= b.limit {
			return false, ErrFull
		}
		*count = *count + 1
	default:
		return false, storeError(err)
	}
	payload, err = b.id.Signer().Encrypt(ctx, rowMarker+string(candidate.wire), b.id.NostrPublicKey())
	if err != nil {
		return false, storeError(err)
	}
	if len(payload) > maxCipher {
		return false, ErrStore
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO records(public_key,payload) VALUES(?,?)
		ON CONFLICT(public_key) DO UPDATE SET payload=excluded.payload`, candidate.record.PublicKey, payload)
	return err == nil, storeError(err)
}
