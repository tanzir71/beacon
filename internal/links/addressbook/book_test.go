package addressbook

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestBookRestartRejectsRollbackExpiredAndWrongIdentity(t *testing.T) {
	ctx := context.Background()
	owner, contact := testIdentity(t), testIdentity(t)
	path := filepath.Join(t.TempDir(), "contacts.db")
	book, err := Open(ctx, path, owner)
	if err != nil {
		t.Fatal(err)
	}
	r := testRecord(contact, recordTime)
	r.NetworkBucket = "private-contact-marker-1197"
	first := signedRecord(t, contact, r)
	if changed, err := book.Import(ctx, first, recordTime); err != nil || !changed {
		t.Fatalf("first import: %v, %v", changed, err)
	}
	r.IssuedAt++
	r.ExpiresAt++
	r.Addresses[0] = "/ip4/192.168.1.9/tcp/4001/p2p/" + r.PeerID
	newer := signedRecord(t, contact, r)
	if changed, err := book.Import(ctx, newer, recordTime.Add(time.Second)); err != nil || !changed {
		t.Fatalf("newer import: %v, %v", changed, err)
	}
	if changed, err := book.Import(ctx, first, recordTime.Add(time.Second)); err != nil || changed {
		t.Fatalf("rollback: %v, %v", changed, err)
	}
	assertEncryptedFiles(t, path, r.NetworkBucket, r.Addresses[0], string(newer))
	if err := book.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := book.Records(ctx, recordTime); !errors.Is(err, ErrClosed) {
		t.Fatalf("read closed book: %v", err)
	}
	assertEncryptedFiles(t, path, r.NetworkBucket, r.Addresses[0], string(newer))
	if wrong, err := Open(ctx, path, testIdentity(t)); !errors.Is(err, ErrStore) {
		if wrong != nil {
			_ = wrong.Close()
		}
		t.Fatalf("wrong identity opened contacts: %v", err)
	}
	book, err = Open(ctx, path, owner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = book.Close() }()
	records, err := book.Records(ctx, recordTime.Add(time.Second))
	if err != nil || len(records) != 1 || !bytes.Equal(records[0], newer) {
		t.Fatalf("restart lost latest signed bytes: %d, %v", len(records), err)
	}
	expiredAt := time.Unix(r.ExpiresAt, 0)
	if changed, err := book.Import(ctx, newer, expiredAt); changed || !errors.Is(err, ErrExpired) {
		t.Fatalf("expired import: %v, %v", changed, err)
	}
	if records, err := book.Records(ctx, expiredAt); err != nil || len(records) != 0 {
		t.Fatalf("expired records exposed to adapter: %d, %v", len(records), err)
	}
	// Mutating a result cannot change stored signed bytes.
	records[0][0] = '!'
	again, err := book.Records(ctx, recordTime.Add(time.Second))
	if err != nil || !bytes.Equal(again[0], newer) {
		t.Fatalf("result aliases stored bytes: %v", err)
	}
}

func assertEncryptedFiles(t *testing.T, path string, plaintext ...string) {
	t.Helper()
	for _, suffix := range []string{"", "-wal", "-shm"} {
		// #nosec G304 -- path belongs to this test's TempDir; suffixes are the fixed SQLite sidecar names above.
		data, err := os.ReadFile(path + suffix)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		for _, value := range plaintext {
			if bytes.Contains(data, []byte(value)) {
				t.Fatalf("signed-record contents leaked to %s", suffix)
			}
		}
	}
}

func TestBookSignatureRejectionAndTransactionalCapacity(t *testing.T) {
	ctx := context.Background()
	book, err := Open(ctx, filepath.Join(t.TempDir(), "contacts.db"), testIdentity(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = book.Close() }()
	// Production has 500 slots; shrink only this private fixture to exercise the
	// same transactional admission without manufacturing hundreds of secrets.
	book.limit = 2
	id := testIdentity(t)
	r := testRecord(id, recordTime)
	bad := signedRecord(t, id, r)
	bad[len(bad)-4] ^= 1
	if changed, err := book.Import(ctx, bad, recordTime); changed || !errors.Is(err, ErrRecord) {
		t.Fatalf("bad signature imported: %v, %v", changed, err)
	}
	if records, err := book.Records(ctx, recordTime); err != nil || len(records) != 0 {
		t.Fatalf("rejected record persisted: %d, %v", len(records), err)
	}
	var wg sync.WaitGroup
	errorsOut := make(chan error, 3)
	// Each contender is valid and distinct; only two can commit.
	for range 3 {
		peer := testIdentity(t)
		b := signedRecord(t, peer, testRecord(peer, recordTime))
		wg.Go(func() {
			_, err := book.Import(ctx, b, recordTime)
			errorsOut <- err
		})
	}
	wg.Wait()
	close(errorsOut)
	full, accepted := 0, 0
	for err := range errorsOut {
		if errors.Is(err, ErrFull) {
			full++
		} else if err != nil {
			t.Fatal(err)
		} else {
			accepted++
		}
	}
	if full != 1 || accepted != 2 {
		t.Fatalf("capacity admission: accepted=%d full=%d", accepted, full)
	}
	if records, err := book.Records(ctx, recordTime); err != nil || len(records) != 2 {
		t.Fatalf("capacity result: %d, %v", len(records), err)
	}
}

func TestBookRejectsCorruptionAndMissingOwnerProof(t *testing.T) {
	for _, mutation := range []string{"UPDATE records SET payload='invalid'", "DELETE FROM owner"} {
		t.Run(mutation, func(t *testing.T) {
			ctx := context.Background()
			owner, contact := testIdentity(t), testIdentity(t)
			path := filepath.Join(t.TempDir(), "contacts.db")
			book, err := Open(ctx, path, owner)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := book.Import(ctx, signedRecord(t, contact, testRecord(contact, recordTime)), recordTime); err != nil {
				t.Fatal(err)
			}
			if err := book.Close(); err != nil {
				t.Fatal(err)
			}
			db, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.ExecContext(ctx, mutation); err != nil {
				t.Fatal(err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			if opened, err := Open(ctx, path, owner); !errors.Is(err, ErrStore) {
				if opened != nil {
					_ = opened.Close()
				}
				t.Fatalf("corrupt store accepted: %v", err)
			}
		})
	}
}
