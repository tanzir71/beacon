package addressbook

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestRecordLookupUsesOnlyTheCurrentRequestedSignedRow(t *testing.T) {
	owner, target, other := testIdentity(t), testIdentity(t), testIdentity(t)
	book, err := Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = book.Close() })
	first := testRecord(target, recordTime)
	wire := signedRecord(t, target, first)
	if _, err := book.Import(t.Context(), wire, recordTime); err != nil {
		t.Fatal(err)
	}
	if _, err := book.Import(t.Context(), signedRecord(t, other, testRecord(other, recordTime)), recordTime); err != nil {
		t.Fatal(err)
	}
	public := target.NostrPublicKey().Hex()
	got, err := book.Record(t.Context(), public, recordTime)
	if err != nil || !bytes.Equal(got, wire) {
		t.Fatal("lookup lost the exact signed row", err)
	}
	got[0] = '!'
	got, err = book.Record(t.Context(), public, recordTime)
	if err != nil || !bytes.Equal(got, wire) {
		t.Fatal("lookup result aliases stored authority", err)
	}
	first.IssuedAt++
	first.ExpiresAt++
	newer := signedRecord(t, target, first)
	if _, err := book.Import(t.Context(), newer, recordTime.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if got, err := book.Record(t.Context(), public, recordTime.Add(time.Second)); err != nil || !bytes.Equal(got, newer) {
		t.Fatal("lookup returned superseded authority", err)
	}
	if got, err := book.Record(t.Context(), public, time.Unix(first.ExpiresAt, 0)); got != nil || !errors.Is(err, ErrExpired) {
		t.Fatal("lookup exposed expired authority", err)
	}
	if got, err := book.Record(t.Context(), owner.NostrPublicKey().Hex(), recordTime); got != nil || err != nil {
		t.Fatal("missing row invented authority", err)
	}
	if _, err := book.Record(t.Context(), "not a public key", recordTime); !errors.Is(err, ErrRecord) {
		t.Fatal("invalid lookup key accepted", err)
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := book.Record(canceled, public, recordTime); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled lookup performed work", err)
	}
	// One observation request must not decrypt the whole 500-record directory.
	// Corruption of another row demonstrates that only the requested row is read.
	if _, err := book.db.ExecContext(t.Context(), "UPDATE records SET payload=? WHERE public_key=?", "unrelated corrupt row", other.NostrPublicKey().Hex()); err != nil {
		t.Fatal(err)
	}
	if got, err := book.Record(t.Context(), public, recordTime.Add(time.Second)); err != nil || !bytes.Equal(got, newer) {
		t.Fatal("scoped lookup enumerated unrelated records", err)
	}
	if _, err := book.db.ExecContext(t.Context(), "UPDATE records SET payload=? WHERE public_key=?", "corrupt requested row", public); err != nil {
		t.Fatal(err)
	}
	if got, err := book.Record(t.Context(), public, recordTime); got != nil || !errors.Is(err, ErrStore) {
		t.Fatal("lookup accepted corrupt requested authority", err)
	}
	if err := book.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := book.Record(t.Context(), public, recordTime); !errors.Is(err, ErrClosed) {
		t.Fatal("closed lookup accepted", err)
	}
}
