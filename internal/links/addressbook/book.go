package addressbook

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/identity"
	_ "modernc.org/sqlite" // Register the selected pure-Go transactional store.
)

const (
	ownerMarker = "beacon/address-book/owner/v1:"
	rowMarker   = "beacon/address-book/record/v1:"
	maxCipher   = 65536
)

var (
	// ErrStore means encrypted ownership or signed stored data failed validation.
	ErrStore = i18n.Errorf("contacts.errorUnverifiedStore")
	// ErrFull means the bounded book cannot add another distinct identity.
	ErrFull = i18n.Errorf("contacts.errorBookFull")
	// ErrClosed means the book no longer owns an open database.
	ErrClosed = i18n.Errorf("contacts.errorBookClosed")
)

// Book owns a local SQLite file, serializes operations with Close and encrypts
// signed records to the installation using the SDK's NIP-44 self-encryption.
// Public identity keys and seed-list digests are plaintext indexes. Callers must
// Close the book. Every dial still needs a current scoped policy authorization;
// stored curator approvals and subject records never grant human verification.
type Book struct {
	mu         sync.Mutex
	db         *sql.DB
	id         *identity.Identity
	limit      int
	seedEpochs map[string]*seedEpoch
	peerEpochs map[string]*peerEpoch
	lifetime   context.Context
	cancel     context.CancelFunc
}

// Open opens a trusted local state path, validates its encrypted identity proof
// and checks every stored signature. It performs no network or resolver I/O.
// The caller supplies a file inside its state directory, never a request path.
func Open(ctx context.Context, path string, id *identity.Identity) (*Book, error) {
	return OpenFor(ctx, context.Background(), path, id)
}

// OpenFor separates the short open operation from the owning service lifetime.
// Ending that lifetime revokes sources before pending store operations join.
func OpenFor(ctx, lifetime context.Context, path string, id *identity.Identity) (*Book, error) {
	if err := lifetime.Err(); err != nil {
		return nil, err
	}
	if path == "" || path == ":memory:" || strings.HasPrefix(path, "file:") || id == nil {
		return nil, i18n.Errorf("contacts.errorLocalStoreRequired")
	}
	// #nosec G703 -- trusted local state path, per Open's contract, not a request path.
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, storeError(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, storeError(err)
	}
	db.SetMaxOpenConns(1)
	owned, cancel := context.WithCancel(lifetime)
	b := &Book{db: db, id: id, limit: MaxRecords, lifetime: owned, cancel: cancel}
	if err := b.initialize(ctx); err != nil {
		cancel()
		return nil, errors.Join(err, db.Close())
	}
	return b, nil
}

// Close waits for current operations and releases the file. It is idempotent.
func (b *Book) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return nil
	}
	b.cancel()
	for _, epoch := range b.seedEpochs {
		epoch.cancel()
	}
	b.seedEpochs = nil
	for _, epoch := range b.peerEpochs {
		epoch.cancel()
	}
	b.peerEpochs = nil
	err := b.db.Close()
	b.db = nil
	return storeError(err)
}

// Import verifies before starting a transaction. Each public key has one latest
// record; older records and exact replays do not change the book. Equal issuance
// times use the smaller canonical event ID, independent of arrival order.
// Expired entries retain their high-water mark and still occupy their slot.
func (b *Book) Import(ctx context.Context, wire []byte, now time.Time) (bool, error) {
	return b.importRecord(ctx, wire, now, nil)
}

func (b *Book) importRecord(ctx context.Context, wire []byte, now time.Time, petname *string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	candidate, err := decodeRecord(wire)
	if err != nil {
		return false, err
	}
	if err := validAt(candidate.record, now); err != nil {
		return false, err
	}
	if petname != nil && !validPetname(*petname) {
		return false, ErrContact
	}
	if petname != nil && candidate.record.PublicKey == b.id.NostrPublicKey().Hex() {
		return false, ErrContact
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return false, ErrClosed
	}
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return false, storeError(err)
	}
	defer func() { _ = tx.Rollback() }()
	var encrypted string
	recordChanged := true
	err = tx.QueryRowContext(ctx, "SELECT payload FROM records WHERE public_key=?", candidate.record.PublicKey).Scan(&encrypted)
	switch {
	case err == nil:
		current, err := b.decrypt(ctx, candidate.record.PublicKey, encrypted)
		if err != nil {
			return false, err
		}
		if !newer(candidate, current) {
			recordChanged = false
		}
	case errors.Is(err, sql.ErrNoRows):
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM records").Scan(&count); err != nil {
			return false, storeError(err)
		}
		if count >= b.limit {
			return false, ErrFull
		}
	default:
		return false, storeError(err)
	}
	if recordChanged {
		encrypted, err = b.id.Signer().Encrypt(ctx, rowMarker+string(candidate.wire), b.id.NostrPublicKey())
		if err != nil {
			return false, storeError(err)
		}
		if len(encrypted) > maxCipher {
			return false, ErrStore
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO records(public_key,payload) VALUES(?,?)
		ON CONFLICT(public_key) DO UPDATE SET payload=excluded.payload`, candidate.record.PublicKey, encrypted); err != nil {
			return false, storeError(err)
		}
	}
	contactChanged := false
	if petname != nil {
		details, exists, err := b.loadDetails(ctx, tx, candidate.record.PublicKey)
		if err != nil {
			return false, err
		}
		if !exists || details.Petname != *petname {
			details.Petname = *petname
			if err := b.saveDetails(ctx, tx, details); err != nil {
				return false, err
			}
			contactChanged = true
		}
	}
	if !recordChanged && !contactChanged {
		return false, nil
	}
	if err := tx.Commit(); err != nil {
		return false, storeError(err)
	}
	if recordChanged {
		b.revokePeer(candidate.record.PublicKey)
	}
	return recordChanged || contactChanged, nil
}

// Records returns independent canonical signed bytes ordered by public key.
// It rechecks signatures and current validity, withholding expired/future records
// from adapters. Stored addresses are claims; callers still enforce dial policy.
func (b *Book) Records(ctx context.Context, now time.Time) ([][]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return nil, ErrClosed
	}
	records, err := b.readAll(ctx, b.db)
	if err != nil {
		return nil, err
	}
	result := make([][]byte, 0, len(records))
	for _, record := range records {
		if validAt(record.record, now) == nil {
			result = append(result, record.wire)
		}
	}
	return result, nil
}

func (b *Book) decrypt(ctx context.Context, public, encrypted string) (verifiedRecord, error) {
	if len(encrypted) > maxCipher {
		return verifiedRecord{}, ErrStore
	}
	plain, err := b.id.Signer().Decrypt(ctx, encrypted, b.id.NostrPublicKey())
	if err != nil || !strings.HasPrefix(plain, rowMarker) {
		return verifiedRecord{}, ErrStore
	}
	v, err := decodeRecord([]byte(strings.TrimPrefix(plain, rowMarker)))
	if err != nil || v.record.PublicKey != public {
		return verifiedRecord{}, ErrStore
	}
	return v, nil
}

type recordReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func (b *Book) readAll(ctx context.Context, reader recordReader) ([]verifiedRecord, error) {
	rows, err := reader.QueryContext(ctx, "SELECT public_key,payload FROM records ORDER BY public_key LIMIT ?", MaxRecords+1)
	if err != nil {
		return nil, storeError(err)
	}
	defer func() { _ = rows.Close() }()
	var result []verifiedRecord
	for rows.Next() {
		var public, payload string
		if err := rows.Scan(&public, &payload); err != nil {
			return nil, storeError(err)
		}
		v, err := b.decrypt(ctx, public, payload)
		if err != nil || len(result) >= MaxRecords {
			return nil, ErrStore
		}
		result = append(result, v)
	}
	if err := rows.Err(); err != nil {
		return nil, storeError(err)
	}
	return result, nil
}

func (b *Book) initialize(ctx context.Context) error {
	_, err := b.db.ExecContext(ctx, `PRAGMA busy_timeout=3000; PRAGMA journal_mode=WAL; PRAGMA synchronous=FULL;
		PRAGMA max_page_count=8192;
		CREATE TABLE IF NOT EXISTS owner(singleton INTEGER PRIMARY KEY CHECK(singleton=1), proof TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS records(public_key TEXT PRIMARY KEY, payload TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS contacts(public_key TEXT PRIMARY KEY, payload TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS dial_state(public_key TEXT PRIMARY KEY, payload TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS local_record(singleton INTEGER PRIMARY KEY CHECK(singleton=1), payload TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS seed_lists(list_key TEXT PRIMARY KEY, payload TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS wan_budget(singleton INTEGER PRIMARY KEY CHECK(singleton=1),payload TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS internet_retry(endpoint_id TEXT PRIMARY KEY,payload TEXT NOT NULL);`)
	if err != nil {
		return storeError(err)
	}
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return storeError(err)
	}
	defer func() { _ = tx.Rollback() }()
	var proof string
	err = tx.QueryRowContext(ctx, "SELECT proof FROM owner WHERE singleton=1").Scan(&proof)
	if errors.Is(err, sql.ErrNoRows) {
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM records)+(SELECT count(*) FROM contacts)+(SELECT count(*) FROM dial_state)+(SELECT count(*) FROM local_record)+(SELECT count(*) FROM seed_lists)+(SELECT count(*) FROM wan_budget)+(SELECT count(*) FROM internet_retry)").Scan(&count); err != nil {
			return storeError(err)
		}
		if count != 0 {
			return ErrStore
		}
		proof, err = b.id.Signer().Encrypt(ctx, ownerMarker+b.id.NostrPublicKey().Hex(), b.id.NostrPublicKey())
		if err != nil {
			return storeError(err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO owner VALUES(1,?)", proof); err != nil {
			return storeError(err)
		}
	} else if err != nil {
		return storeError(err)
	}
	if len(proof) > 1024 {
		return ErrStore
	}
	plain, err := b.id.Signer().Decrypt(ctx, proof, b.id.NostrPublicKey())
	if err != nil || plain != ownerMarker+b.id.NostrPublicKey().Hex() {
		return ErrStore
	}
	if _, err := b.readAll(ctx, tx); err != nil {
		return err
	}
	if _, err := b.readContacts(ctx, tx); err != nil {
		return err
	}
	if err := b.validateDialStates(ctx, tx); err != nil {
		return err
	}
	if err := b.validateInternetBudget(ctx, tx); err != nil {
		return err
	}
	if _, _, _, err := b.loadLocalPublication(ctx, tx); err != nil {
		return err
	}
	return storeError(tx.Commit())
}

func storeError(err error) error {
	if err == nil {
		return nil
	}
	return i18n.Errorf("contacts.errorStoreOperation", err)
}
