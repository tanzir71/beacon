package addressbook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/identity"
)

func offlineTestBook(t *testing.T, id *identity.Identity) *Book {
	t.Helper()
	b, err := Open(t.Context(), filepath.Join(t.TempDir(), "contacts.db"), id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	return b
}

func TestOfflineBookPreservesSavedChoicesLocalNamesTrustAndNewerRecords(t *testing.T) {
	a, b, c, d, e := testIdentity(t), testIdentity(t), testIdentity(t), testIdentity(t), testIdentity(t)
	source, target := offlineTestBook(t, a), offlineTestBook(t, b)
	for _, item := range []struct {
		id    *identity.Identity
		saved bool
	}{{b, true}, {c, true}, {d, false}, {e, true}} {
		wire := signedRecord(t, item.id, testRecord(item.id, recordTime))
		var err error
		if item.saved {
			_, err = source.Accept(t.Context(), wire, "source-private-petname", recordTime)
		} else {
			_, err = source.Import(t.Context(), wire, recordTime)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	number, err := identity.SafetyNumber(a.NostrPublicKey().Hex(), c.NostrPublicKey().Hex())
	if err != nil {
		t.Fatal(err)
	}
	if err := source.Confirm(t.Context(), c.NostrPublicKey().Hex(), number, recordTime); err != nil {
		t.Fatal(err)
	}
	newer := testRecord(c, recordTime.Add(time.Minute))
	if _, err := target.Accept(t.Context(), signedRecord(t, c, newer), "my-local-name", recordTime.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	number, err = identity.SafetyNumber(b.NostrPublicKey().Hex(), c.NostrPublicKey().Hex())
	if err != nil {
		t.Fatal(err)
	}
	if err := target.Confirm(t.Context(), c.NostrPublicKey().Hex(), number, recordTime.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	// USB can arrive after route claims expire. Authentic history survives, but
	// no expired address may become available to a dialing adapter.
	later := recordTime.Add(48 * time.Hour)
	wire, err := source.ExportOffline(t.Context())
	if err != nil || bytes.Contains(wire, []byte("source-private-petname")) || bytes.Contains(wire, []byte("verified_at")) {
		t.Fatal("private preference/comparison escaped", err)
	}
	again, err := source.ExportOffline(t.Context())
	if err != nil || !bytes.Equal(wire, again) {
		t.Fatal("unstable source snapshot", err)
	}
	result, err := target.MergeOffline(t.Context(), wire, later)
	if err != nil || result.Records != 2 || result.Contacts != 1 {
		t.Fatal("wrong merge; self/newer/local distinctions lost", result, err)
	}
	contacts, err := target.Contacts(t.Context())
	if err != nil || len(contacts) != 2 {
		t.Fatal(contacts, err)
	}
	for _, contact := range contacts {
		switch contact.Record.PublicKey {
		case c.NostrPublicKey().Hex():
			if contact.Petname != "my-local-name" || contact.VerifiedAt != recordTime.Add(time.Minute).Unix() || contact.Record.IssuedAt != newer.IssuedAt {
				t.Fatal("source downgraded local record/preferences", contact)
			}
		case e.NostrPublicKey().Hex():
			if contact.Petname != "" || contact.VerifiedAt != 0 {
				t.Fatal("import fabricated a local name or human verification", contact)
			}
		default:
			t.Fatal("learned identity or self became a saved contact", contact)
		}
	}
	if records, err := target.Records(t.Context(), later); err != nil || len(records) != 0 {
		t.Fatal("expired route claims were offered for dialing", len(records), err)
	}
	before := offlineRows(t, target)
	if result, err := target.MergeOffline(t.Context(), wire, later); err != nil || result != (OfflineMergeResult{}) || before != offlineRows(t, target) {
		t.Fatal("duplicate merge rewrote private state", result, err)
	}
	assertEncryptedFiles(t, target.pathForOfflineTest(t), "my-local-name", "source-private-petname", string(wire))
	path := target.pathForOfflineTest(t)
	if err := target.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(t.Context(), path, b)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reopened.Close() }()
	if got, err := reopened.Contacts(t.Context()); err != nil || !reflect.DeepEqual(contacts, got) {
		t.Fatal("restart lost merged contacts/trust", got, err)
	}
	wire[0] ^= 1
	if after, err := source.ExportOffline(t.Context()); err != nil || !bytes.Equal(again, after) {
		t.Fatal("export result aliases owned bytes", err)
	}
}

func (b *Book) pathForOfflineTest(t *testing.T) string {
	t.Helper()
	var index int
	var name, path string
	if err := b.db.QueryRowContext(t.Context(), "PRAGMA database_list").Scan(&index, &name, &path); err != nil {
		t.Fatal(err)
	}
	return path
}

func offlineRows(t *testing.T, b *Book) string {
	t.Helper()
	rows, err := b.db.QueryContext(t.Context(), "SELECT 'record',public_key,payload FROM records UNION ALL SELECT 'contact',public_key,payload FROM contacts ORDER BY 1,2")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var result strings.Builder
	for rows.Next() {
		var kind, key, payload string
		if err := rows.Scan(&kind, &key, &payload); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&result, "%s %s %s\n", kind, key, payload)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return result.String()
}

func TestOfflineBookRejectsMalformedFutureAndOverCapacityBatchesAtomically(t *testing.T) {
	source := offlineTestBook(t, testIdentity(t))
	for range 2 {
		other := testIdentity(t)
		if _, err := source.Accept(t.Context(), signedRecord(t, other, testRecord(other, recordTime)), "private", recordTime); err != nil {
			t.Fatal(err)
		}
	}
	wire, err := source.ExportOffline(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var book offlineBook
	if err := json.Unmarshal(wire, &book); err != nil {
		t.Fatal(err)
	}
	encode := func(value offlineBook) []byte {
		t.Helper()
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	bad := [][]byte{nil, []byte(`{"version":1,"records":null}`), []byte(`{"version":1,"records":[],"verified_at":1}`), []byte(`{"version":1,"version":1,"records":[]}`), bytes.Repeat([]byte("x"), MaxOfflineBytes+1)}
	for _, mutate := range []func(*offlineBook){
		func(b *offlineBook) { b.Version++ },
		func(b *offlineBook) { b.Records[0], b.Records[1] = b.Records[1], b.Records[0] },
		func(b *offlineBook) { b.Records[1] = b.Records[0] },
		func(b *offlineBook) { b.Records[1].Record = json.RawMessage(`{}`) },
		func(b *offlineBook) {
			b.Records[1].Record = json.RawMessage(`{"payload":"` + strings.Repeat("x", MaxRecordBytes) + `"}`)
		},
		func(b *offlineBook) {
			var event nostr.Event
			if err := json.Unmarshal(b.Records[1].Record, &event); err != nil {
				t.Fatal(err)
			}
			event.Sig[0] ^= 1
			b.Records[1].Record = []byte(event.String())
		},
		func(b *offlineBook) { b.Records = make([]offlineRecord, MaxRecords+1) },
	} {
		copyBook := book
		copyBook.Records = append([]offlineRecord(nil), book.Records...)
		mutate(&copyBook)
		bad = append(bad, encode(copyBook))
	}
	for _, candidate := range bad {
		target := offlineTestBook(t, testIdentity(t))
		before := offlineRows(t, target)
		if result, err := target.MergeOffline(t.Context(), candidate, recordTime); err == nil || result != (OfflineMergeResult{}) || before != offlineRows(t, target) {
			t.Fatal("malformed batch partially changed store", result, err)
		}
	}
	target := offlineTestBook(t, testIdentity(t))
	target.limit = 1 // Exercise rollback without changing the product's 500-row cap.
	before := offlineRows(t, target)
	if result, err := target.MergeOffline(t.Context(), wire, recordTime); !errors.Is(err, ErrFull) || result != (OfflineMergeResult{}) || before != offlineRows(t, target) {
		t.Fatal("capacity failure committed a prefix", result, err)
	}
	if result, err := target.MergeOffline(t.Context(), wire, recordTime.Add(-FutureSkew-time.Second)); !errors.Is(err, ErrRecord) || result != (OfflineMergeResult{}) {
		t.Fatal("future claims were accepted", result, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := target.ExportOffline(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled export", err)
	}
	if _, err := target.MergeOffline(ctx, wire, recordTime); !errors.Is(err, context.Canceled) || before != offlineRows(t, target) {
		t.Fatal("cancelled merge changed store", err)
	}
}

func TestOfflineBookExportsAndMergesEveryRecordAtCapacity(t *testing.T) {
	source, target := offlineTestBook(t, testIdentity(t)), offlineTestBook(t, testIdentity(t))
	for index := range MaxRecords {
		other := testIdentity(t)
		wire := signedRecord(t, other, testRecord(other, recordTime))
		if _, err := source.Accept(t.Context(), wire, fmt.Sprintf("local-%d", index), recordTime); err != nil {
			t.Fatal(index, err)
		}
	}
	wire, err := source.ExportOffline(t.Context())
	if err != nil || len(wire) > MaxOfflineBytes {
		t.Fatal(err)
	}
	result, err := target.MergeOffline(t.Context(), wire, recordTime)
	if err != nil || result.Records != MaxRecords || result.Contacts != MaxRecords {
		t.Fatal("full snapshot omitted records/choices", result, err)
	}
	contacts, err := target.Contacts(t.Context())
	if err != nil || len(contacts) != MaxRecords {
		t.Fatal(len(contacts), err)
	}
	for _, contact := range contacts {
		if contact.Petname != "" || contact.VerifiedAt != 0 {
			t.Fatal("source preference or trust was copied")
		}
	}
	if result, err := target.MergeOffline(t.Context(), wire, recordTime); err != nil || result != (OfflineMergeResult{}) {
		t.Fatal("full duplicate was not idempotent", result, err)
	}
}
