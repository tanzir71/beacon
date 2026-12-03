package snapshot

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/tanzir71/beacon/internal/bundle"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/policy"
	"lukechampine.com/blake3"
	_ "modernc.org/sqlite" // The existing pure-Go transactional store.
)

const storeDomain = "beacon/saved-site-store/v1:"
const maxStoredChunks = MaxFiles + MaxTotalBytes/ChunkBytes
const maxManifestCipher = 4 * (MaxManifestBytes + 2048 + 512)
const maxChunkCipher = 4 * (ChunkBytes + 512)
const maxStoreFileBytes = 512 << 20

var ErrMissing = i18n.Errorf("sites.savedMissing")

// Store owns encrypted immutable chunks and resumable manifest state. Public
// digests/byte sizes are indexes; manifests, site choices and file bytes use the
// same SDK self-encryption as the address book. Network I/O never holds its gate.
type Store struct {
	db       *sql.DB
	root     *os.Root
	id       *identity.Identity
	ctx      context.Context
	cancel   context.CancelFunc
	gate     chan struct{}
	once     sync.Once
	closeErr error
}

type storedManifest struct {
	Peer     string          `json:"peer"`
	Slug     string          `json:"slug"`
	Wire     json.RawMessage `json:"wire"`
	Complete bool            `json:"complete"`
}

type SavedSite struct {
	ID       string `json:"id"`
	Peer     string `json:"peer"`
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	AsOf     int64  `json:"as_of"`
	Bytes    int64  `json:"bytes"`
	Complete bool   `json:"complete"`
}

// OpenStore is explicit local owner work, not a constructor or discovery action.
// Directory must be dedicated private state outside configured source folders.
func OpenStore(ctx, lifetime context.Context, directory string, id *identity.Identity) (*Store, error) {
	if id == nil || id.Signer() == nil || !filepath.IsAbs(directory) || filepath.Clean(directory) != directory || lifetime.Err() != nil {
		return nil, ErrInvalid
	}
	root, err := bundle.OpenPrivateRoot(ctx, directory)
	if err != nil {
		return nil, err
	}
	for _, name := range []string{"saved-sites.db", "saved-sites.db-wal", "saved-sites.db-shm", "saved-sites.db-journal"} {
		info, inspectErr := root.Lstat(name)
		if inspectErr == nil && (!info.Mode().IsRegular() || info.Size() > maxStoreFileBytes) {
			_ = root.Close()
			return nil, ErrInvalid
		}
		if inspectErr != nil && !errors.Is(inspectErr, os.ErrNotExist) {
			_ = root.Close()
			return nil, inspectErr
		}
	}
	// SQLite requires a trusted local filename. Preflight through the protected
	// root rejects a symlink/nonregular database before the driver opens it.
	info, err := root.Lstat("saved-sites.db")
	if err == nil && !info.Mode().IsRegular() {
		_ = root.Close()
		return nil, ErrInvalid
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		_ = root.Close()
		return nil, err
	}
	if errors.Is(err, os.ErrNotExist) {
		file, createErr := root.OpenFile("saved-sites.db", os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
		if createErr != nil {
			_ = root.Close()
			return nil, createErr
		}
		if err := file.Close(); err != nil {
			_ = root.Close()
			return nil, err
		}
	}
	db, err := sql.Open("sqlite", filepath.Join(directory, "saved-sites.db"))
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	db.SetMaxOpenConns(1)
	owned, cancel := context.WithCancel(lifetime)
	s := &Store{db: db, root: root, id: id, ctx: owned, cancel: cancel, gate: make(chan struct{}, 1)}
	if err := s.initialize(ctx); err != nil {
		return nil, errors.Join(err, s.Close())
	}
	return s, nil
}

func (s *Store) enter(ctx context.Context) (context.Context, func(), error) {
	if s == nil || ctx.Err() != nil {
		return nil, nil, ErrInvalid
	}
	select {
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	case <-s.ctx.Done():
		return nil, nil, s.ctx.Err()
	case s.gate <- struct{}{}:
	}
	if s.ctx.Err() != nil {
		<-s.gate
		return nil, nil, s.ctx.Err()
	}
	op, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(s.ctx, cancel)
	return op, func() { stop(); cancel(); <-s.gate }, nil
}

func (s *Store) Close() error {
	if s == nil {
		return nil
	}
	s.once.Do(func() {
		s.cancel()
		s.gate <- struct{}{}
		defer func() { <-s.gate }()
		s.closeErr = errors.Join(s.db.Close(), s.root.Close())
	})
	return s.closeErr
}

func (s *Store) seal(ctx context.Context, kind, key string, data []byte) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return s.id.Signer().Encrypt(ctx, storeDomain+kind+":"+key+":"+string(data), s.id.NostrPublicKey())
}
func (s *Store) unseal(ctx context.Context, kind, key, payload string, limit int) ([]byte, error) {
	if ctx.Err() != nil || len(payload) < 132 || len(payload) > 4*(limit+512) {
		return nil, ErrInvalid
	}
	plain, err := s.id.Signer().Decrypt(ctx, payload, s.id.NostrPublicKey())
	prefix := storeDomain + kind + ":" + key + ":"
	if err != nil || !strings.HasPrefix(plain, prefix) || len(plain)-len(prefix) > limit || ctx.Err() != nil {
		return nil, ErrInvalid
	}
	return []byte(strings.TrimPrefix(plain, prefix)), nil
}

func (s *Store) initialize(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `PRAGMA page_size=4096; PRAGMA busy_timeout=2000; PRAGMA journal_mode=WAL; PRAGMA synchronous=FULL; PRAGMA trusted_schema=OFF;
PRAGMA max_page_count=131072;
CREATE TABLE IF NOT EXISTS owner(singleton INTEGER PRIMARY KEY CHECK(singleton=1),payload TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS manifests(id TEXT PRIMARY KEY,size INTEGER NOT NULL CHECK(size>0),payload TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS chunks(hash TEXT PRIMARY KEY,size INTEGER NOT NULL CHECK(size>0),payload TEXT NOT NULL);`)
	if err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS incoming(key TEXT PRIMARY KEY,size INTEGER NOT NULL CHECK(size>=0),payload TEXT NOT NULL);`); err != nil {
		return err
	}
	var pageSize int
	if err := s.db.QueryRowContext(ctx, "PRAGMA page_size").Scan(&pageSize); err != nil {
		return err
	}
	if pageSize != 4096 {
		return ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var payload string
	err = tx.QueryRowContext(ctx, "SELECT CASE WHEN length(payload)<=1024 THEN payload ELSE '' END FROM owner WHERE singleton=1").Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM manifests)+(SELECT count(*) FROM chunks)+(SELECT count(*) FROM incoming)").Scan(&count); err != nil {
			return err
		}
		if count != 0 {
			return ErrInvalid
		}
		payload, err = s.seal(ctx, "owner", "owner", []byte(s.id.NostrPublicKey().Hex()))
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO owner VALUES(1,?)", payload); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	owner, err := s.unseal(ctx, "owner", "owner", payload, 64)
	if err != nil || string(owner) != s.id.NostrPublicKey().Hex() {
		return ErrInvalid
	}
	if err := s.capacity(ctx, tx, 0, 0, 0); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, "SELECT CASE WHEN length(id)=64 THEN id ELSE '' END,size,CASE WHEN length(payload)<=? THEN payload ELSE '' END FROM manifests ORDER BY id LIMIT ?", maxManifestCipher, policy.MaxPeers+1)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id, payload string
		var size int
		if err := rows.Scan(&id, &size, &payload); err != nil {
			_ = rows.Close()
			return err
		}
		if _, _, err := s.decodeManifest(ctx, id, size, payload); err != nil {
			_ = rows.Close()
			return err
		}
	}
	rowsErr := rows.Err()
	if err := rows.Close(); err != nil {
		return err
	}
	if rowsErr != nil {
		return rowsErr
	}
	if _, err := s.incomingList(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

type storeReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (s *Store) capacity(ctx context.Context, reader storeReader, manifestCount, chunkCount int, bytes int64) error {
	var manifests, chunks, incoming int
	var total, minManifest, maxManifest, minChunk, maxChunk int64
	err := reader.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM manifests),(SELECT count(*) FROM chunks),(SELECT count(*) FROM incoming),
(SELECT coalesce(sum(size),0) FROM manifests)+(SELECT coalesce(sum(size),0) FROM chunks)+(SELECT coalesce(sum(size),0) FROM incoming),
(SELECT coalesce(min(size),1) FROM manifests),(SELECT coalesce(max(size),1) FROM manifests),
(SELECT coalesce(min(size),1) FROM chunks),(SELECT coalesce(max(size),1) FROM chunks)`).Scan(&manifests, &chunks, &incoming, &total, &minManifest, &maxManifest, &minChunk, &maxChunk)
	if err != nil {
		return err
	}
	if manifests+manifestCount > policy.MaxPeers || incoming > policy.MaxPeers || chunks+chunkCount > maxStoredChunks || total+bytes > MaxTotalBytes || total+bytes < 0 || minManifest < 1 || maxManifest > MaxManifestBytes || minChunk < 1 || maxChunk > ChunkBytes {
		return ErrInvalid
	}
	return nil
}

func (s *Store) decodeManifest(ctx context.Context, id string, size int, payload string) (storedManifest, Verified, error) {
	var record storedManifest
	if !ValidHash(id) || size < 1 || size > MaxManifestBytes {
		return record, Verified{}, ErrInvalid
	}
	plain, err := s.unseal(ctx, "manifest", id, payload, MaxManifestBytes+2048)
	if err != nil {
		return record, Verified{}, err
	}
	if json.Unmarshal(plain, &record) != nil {
		return record, Verified{}, ErrInvalid
	}
	canonical, err := json.Marshal(record)
	if err != nil || !bytes.Equal(canonical, plain) || len(record.Wire) != size {
		return record, Verified{}, ErrInvalid
	}
	proof, err := Verify(record.Wire, record.Peer, record.Slug)
	if err != nil || proof.ID != id {
		return record, Verified{}, ErrInvalid
	}
	return record, proof, nil
}

func (s *Store) manifest(ctx context.Context, reader storeReader, id string) (storedManifest, Verified, error) {
	if !ValidHash(id) {
		return storedManifest{}, Verified{}, ErrInvalid
	}
	var size int
	var payload string
	err := reader.QueryRowContext(ctx, "SELECT size,CASE WHEN length(payload)<=? THEN payload ELSE '' END FROM manifests WHERE id=?", maxManifestCipher, id).Scan(&size, &payload)
	if errors.Is(err, sql.ErrNoRows) {
		return storedManifest{}, Verified{}, ErrMissing
	}
	if err != nil {
		return storedManifest{}, Verified{}, err
	}
	return s.decodeManifest(ctx, id, size, payload)
}

// Begin retains authenticated metadata before downloading. Equal re-admission
// preserves already verified chunks and an existing completed copy across restarts.
func (s *Store) Begin(ctx context.Context, wire []byte, peer, slug string) (SavedSite, error) {
	proof, err := Verify(wire, peer, slug)
	if err != nil {
		return SavedSite{}, err
	}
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
	old, _, err := s.manifest(ctx, tx, proof.ID)
	if err == nil {
		if !bytes.Equal(old.Wire, proof.Wire) {
			return SavedSite{}, ErrInvalid
		}
		return savedSite(proof, old.Complete), nil
	}
	if !errors.Is(err, ErrMissing) {
		return SavedSite{}, err
	}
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
	if err := tx.Commit(); err != nil {
		return SavedSite{}, err
	}
	return savedSite(proof, false), nil
}

func savedSite(proof Verified, complete bool) SavedSite {
	return SavedSite{ID: proof.ID, Peer: proof.Signer, Slug: proof.Manifest.Slug, Name: proof.Manifest.Name, AsOf: proof.AsOf.Unix(), Bytes: proof.Total, Complete: complete}
}

func (s *Store) chunk(ctx context.Context, reader storeReader, hash string, size int) ([]byte, error) {
	var storedSize int
	var payload string
	err := reader.QueryRowContext(ctx, "SELECT size,CASE WHEN length(payload)<=? THEN payload ELSE '' END FROM chunks WHERE hash=?", maxChunkCipher, hash).Scan(&storedSize, &payload)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrMissing
	}
	if err != nil {
		return nil, err
	}
	if size < 1 || size > ChunkBytes || storedSize != size {
		return nil, ErrInvalid
	}
	data, err := s.unseal(ctx, "chunk", hash, payload, size)
	if err != nil || len(data) != size || Hash(data) != hash {
		return nil, ErrInvalid
	}
	return data, nil
}

func (s *Store) PutChunk(ctx context.Context, id, hash string, data []byte) error {
	if len(data) < 1 || len(data) > ChunkBytes || !ValidHash(hash) || Hash(data) != hash {
		return ErrInvalid
	}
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
	_, proof, err := s.manifest(ctx, tx, id)
	if err != nil {
		return err
	}
	if size, known := proof.Chunks[hash]; !known || size != len(data) {
		return ErrInvalid
	}
	_, err = s.chunk(ctx, tx, hash, len(data))
	if err == nil {
		return nil
	}
	if !errors.Is(err, ErrMissing) {
		return err
	}
	if err := s.capacity(ctx, tx, 0, 1, int64(len(data))); err != nil {
		return err
	}
	payload, err := s.seal(ctx, "chunk", hash, data)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO chunks VALUES(?,?,?)", hash, len(data), payload); err != nil {
		return err
	}
	return tx.Commit()
}

// Missing validates existing encrypted chunks too. Corrupt rows fail closed;
// they are never silently treated as missing and overwritten by a fresh download.
func (s *Store) Missing(ctx context.Context, id string) ([]string, error) {
	ctx, release, err := s.enter(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	_, proof, err := s.manifest(ctx, s.db, id)
	if err != nil {
		return nil, err
	}
	missing := []string{}
	for hash, size := range proof.Chunks {
		if _, err := s.chunk(ctx, s.db, hash, size); errors.Is(err, ErrMissing) {
			missing = append(missing, hash)
		} else if err != nil {
			return nil, err
		}
	}
	slices.Sort(missing)
	return missing, nil
}

// Finish authenticates every stored chunk and complete file before publishing
// the encrypted completion fact. An incomplete/tampered transfer remains inert.
func (s *Store) Finish(ctx context.Context, id string) (SavedSite, error) {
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
	record, proof, err := s.manifest(ctx, tx, id)
	if err != nil {
		return SavedSite{}, err
	}
	if err := s.verifyFiles(ctx, tx, proof); err != nil {
		return SavedSite{}, err
	}
	if record.Complete {
		return savedSite(proof, true), nil
	}
	record.Complete = true
	encoded, err := json.Marshal(record)
	if err != nil {
		return SavedSite{}, err
	}
	payload, err := s.seal(ctx, "manifest", id, encoded)
	if err != nil {
		return SavedSite{}, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE manifests SET payload=? WHERE id=?", payload, id); err != nil {
		return SavedSite{}, err
	}
	if err := tx.Commit(); err != nil {
		return SavedSite{}, err
	}
	return savedSite(proof, true), nil
}

func (s *Store) verifyFiles(ctx context.Context, reader storeReader, proof Verified) error {
	for _, file := range proof.Manifest.Files {
		hash := blake3.New(32, nil)
		var total int64
		for _, chunkHash := range file.Chunks {
			data, err := s.chunk(ctx, reader, chunkHash, proof.Chunks[chunkHash])
			if err != nil {
				return err
			}
			_, _ = hash.Write(data)
			total += int64(len(data))
		}
		if total != file.Size || hex.EncodeToString(hash.Sum(nil)) != file.BLAKE3 {
			return ErrInvalid
		}
	}
	return ctx.Err()
}

func (s *Store) List(ctx context.Context) ([]SavedSite, error) {
	ctx, release, err := s.enter(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	rows, err := s.db.QueryContext(ctx, "SELECT CASE WHEN length(id)=64 THEN id ELSE '' END,size,CASE WHEN length(payload)<=? THEN payload ELSE '' END FROM manifests ORDER BY id LIMIT ?", maxManifestCipher, policy.MaxPeers+1)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	result := []SavedSite{}
	for rows.Next() {
		if len(result) >= policy.MaxPeers {
			return nil, ErrInvalid
		}
		var id, payload string
		var size int
		if err := rows.Scan(&id, &size, &payload); err != nil {
			return nil, err
		}
		record, proof, err := s.decodeManifest(ctx, id, size, payload)
		if err != nil {
			return nil, err
		}
		result = append(result, savedSite(proof, record.Complete))
	}
	return result, rows.Err()
}

func (s *Store) Copy(ctx context.Context, id string) (Verified, error) {
	ctx, release, err := s.enter(ctx)
	if err != nil {
		return Verified{}, err
	}
	defer release()
	record, proof, err := s.manifest(ctx, s.db, id)
	if err != nil {
		return Verified{}, err
	}
	if !record.Complete {
		return Verified{}, ErrMissing
	}
	if err := s.verifyFiles(ctx, s.db, proof); err != nil {
		return Verified{}, err
	}
	return proof, nil
}

// ReadChunk serves only a chunk authenticated by this complete manifest. An
// unrelated cached hash is never reachable through another copy's grant.
func (s *Store) ReadChunk(ctx context.Context, id, hash string) ([]byte, error) {
	if !ValidHash(id) || !ValidHash(hash) {
		return nil, ErrInvalid
	}
	ctx, release, err := s.enter(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	record, proof, err := s.manifest(ctx, s.db, id)
	if err != nil {
		return nil, err
	}
	if !record.Complete {
		return nil, ErrMissing
	}
	size, found := proof.Chunks[hash]
	if !found {
		return nil, ErrMissing
	}
	return s.chunk(ctx, s.db, hash, size)
}

// ReadFile returns at most one response-sized verified range, even across chunk
// boundaries. The caller applies browser MIME/sandbox/total-response policy.
func (s *Store) ReadFile(ctx context.Context, id, path string, offset int64, size int) ([]byte, error) {
	if !bundle.PortableSitePath(path) || offset < 0 || size < 1 || size > ChunkBytes {
		return nil, ErrInvalid
	}
	ctx, release, err := s.enter(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	record, proof, err := s.manifest(ctx, s.db, id)
	if err != nil {
		return nil, err
	}
	if !record.Complete {
		return nil, ErrMissing
	}
	index := slices.IndexFunc(proof.Manifest.Files, func(file File) bool { return file.Path == path })
	if index < 0 {
		return nil, ErrMissing
	}
	file := proof.Manifest.Files[index]
	if offset > file.Size {
		return nil, ErrInvalid
	}
	length := min(int64(size), file.Size-offset)
	result := make([]byte, 0, int(length))
	for int64(len(result)) < length {
		position := offset + int64(len(result))
		n := int(position / ChunkBytes)
		hash := file.Chunks[n]
		data, err := s.chunk(ctx, s.db, hash, proof.Chunks[hash])
		if err != nil {
			return nil, err
		}
		start := int(position % ChunkBytes)
		take := min(len(data)-start, int(length)-len(result))
		result = append(result, data[start:start+take]...)
	}
	return result, nil
}

// Forget removes one transfer/copy and garbage-collects only unreferenced chunks
// in the same transaction. Other complete and resumable manifests keep theirs.
func (s *Store) Forget(ctx context.Context, id string) error {
	if !ValidHash(id) {
		return ErrInvalid
	}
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
	if _, _, err := s.manifest(ctx, tx, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM manifests WHERE id=?", id); err != nil {
		return err
	}
	if err := s.capacity(ctx, tx, 0, 0, 0); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, "SELECT CASE WHEN length(id)=64 THEN id ELSE '' END,size,CASE WHEN length(payload)<=? THEN payload ELSE '' END FROM manifests LIMIT ?", maxManifestCipher, policy.MaxPeers+1)
	if err != nil {
		return err
	}
	used := make(map[string]bool)
	for rows.Next() {
		var id, payload string
		var size int
		if err := rows.Scan(&id, &size, &payload); err != nil {
			_ = rows.Close()
			return err
		}
		_, proof, err := s.decodeManifest(ctx, id, size, payload)
		if err != nil {
			_ = rows.Close()
			return err
		}
		for hash := range proof.Chunks {
			used[hash] = true
		}
	}
	rowsErr := rows.Err()
	_ = rows.Close()
	if rowsErr != nil {
		return rowsErr
	}
	rows, err = tx.QueryContext(ctx, "SELECT hash FROM chunks LIMIT ?", maxStoredChunks+1)
	if err != nil {
		return err
	}
	var unused []string
	count := 0
	for rows.Next() {
		count++
		if count > maxStoredChunks {
			_ = rows.Close()
			return ErrInvalid
		}
		var hash string
		if err := rows.Scan(&hash); err != nil {
			_ = rows.Close()
			return err
		}
		if !ValidHash(hash) {
			_ = rows.Close()
			return ErrInvalid
		}
		if !used[hash] {
			unused = append(unused, hash)
		}
	}
	rowsErr = rows.Err()
	_ = rows.Close()
	if rowsErr != nil {
		return rowsErr
	}
	for _, hash := range unused {
		if _, err := tx.ExecContext(ctx, "DELETE FROM chunks WHERE hash=?", hash); err != nil {
			return err
		}
	}
	return tx.Commit()
}
