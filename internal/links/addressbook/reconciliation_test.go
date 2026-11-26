package addressbook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/i18n"
)

func TestEqualTimestampConvergesAndCapacityAllowsRefresh(t *testing.T) {
	ctx := context.Background()
	owner, contact := testIdentity(t), testIdentity(t)
	r := testRecord(contact, recordTime)
	left := signedRecord(t, contact, r)
	r.NetworkBucket = "second-claim"
	right := signedRecord(t, contact, r)
	var a, b nostr.Event
	if err := json.Unmarshal(left, &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(right, &b); err != nil {
		t.Fatal(err)
	}
	winner := left
	if bytes.Compare(a.ID[:], b.ID[:]) > 0 {
		winner = right
	}
	for _, order := range [][][]byte{{left, right}, {right, left}} {
		book, err := Open(ctx, filepath.Join(t.TempDir(), "contacts.db"), owner)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = book.Close() })
		book.limit = 1
		for _, wire := range order {
			if _, err := book.Import(ctx, wire, recordTime); err != nil {
				t.Fatal(err)
			}
		}
		got, err := book.Records(ctx, recordTime)
		if err != nil || len(got) != 1 || !bytes.Equal(got[0], winner) {
			t.Fatalf("arrival order changed winner: %v", err)
		}
		r.IssuedAt++
		refreshed := signedRecord(t, contact, r)
		if changed, err := book.Import(ctx, refreshed, recordTime.Add(2*time.Second)); err != nil || !changed {
			t.Fatalf("capacity prevented refresh: %v, %v", changed, err)
		}
	}
}

func TestExpiredHighWaterMarkPreventsResurrection(t *testing.T) {
	ctx := context.Background()
	owner, contact := testIdentity(t), testIdentity(t)
	path := filepath.Join(t.TempDir(), "contacts.db")
	book, err := Open(ctx, path, owner)
	if err != nil {
		t.Fatal(err)
	}
	old := testRecord(contact, recordTime)
	oldWire := signedRecord(t, contact, old) // Long-lived old endpoint.
	current := testRecord(contact, recordTime.Add(time.Minute))
	current.ExpiresAt = recordTime.Add(2 * time.Minute).Unix()
	if _, err := book.Import(ctx, signedRecord(t, contact, current), recordTime.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := book.Close(); err != nil {
		t.Fatal(err)
	}
	book, err = Open(ctx, path, owner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = book.Close() }()
	now := recordTime.Add(3 * time.Minute)
	if changed, err := book.Import(ctx, oldWire, now); err != nil || changed {
		t.Fatalf("old unexpired address resurrected: %v, %v", changed, err)
	}
	if got, err := book.Records(ctx, now); err != nil || len(got) != 0 {
		t.Fatalf("expired latest record exposed: %d, %v", len(got), err)
	}
}

func TestBookCancellationAndLocalizedFailures(t *testing.T) {
	ctx := context.Background()
	owner, contact := testIdentity(t), testIdentity(t)
	book, err := Open(ctx, filepath.Join(t.TempDir(), "contacts.db"), owner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = book.Close() }()
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if changed, err := book.Import(cancelled, signedRecord(t, contact, testRecord(contact, recordTime)), recordTime); changed || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled import: %v, %v", changed, err)
	}
	if _, err := book.Records(cancelled, recordTime); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled query: %v", err)
	}
	for _, err := range []error{ErrRecord, ErrExpired, ErrStore, ErrFull, ErrClosed, storeError(context.DeadlineExceeded)} {
		if i18n.ErrorText("bn", err) == i18n.ErrorText("en", err) {
			t.Fatalf("unlocalized owned failure: %v", err)
		}
	}
	if err := storeError(context.DeadlineExceeded); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("store wrapper lost cause: %v", err)
	}
	if got, err := book.Records(ctx, recordTime); err != nil || len(got) != 0 {
		t.Fatalf("cancelled import changed book: %d, %v", len(got), err)
	}
}
