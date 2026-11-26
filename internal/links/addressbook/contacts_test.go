package addressbook

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/identity"
)

func TestAcceptedContactsRequireExplicitSafetyComparisonAndSurviveReopen(t *testing.T) {
	ctx := context.Background()
	owner, other := testIdentity(t), testIdentity(t)
	path := filepath.Join(t.TempDir(), "contacts.db")
	book, err := Open(ctx, path, owner)
	if err != nil {
		t.Fatal(err)
	}
	wire := signedRecord(t, other, testRecord(other, recordTime))
	if _, err := book.Import(ctx, wire, recordTime); err != nil {
		t.Fatal(err)
	}
	if contacts, err := book.Contacts(ctx); err != nil || len(contacts) != 0 {
		t.Fatalf("record import became a human contact: %+v, %v", contacts, err)
	}
	if _, err := book.Accept(ctx, wire, "My friend <literal>", recordTime); err != nil {
		t.Fatal(err)
	}
	read := func() Contact {
		t.Helper()
		contacts, err := book.Contacts(ctx)
		if err != nil || len(contacts) != 1 {
			t.Fatalf("contacts: %+v, %v", contacts, err)
		}
		return contacts[0]
	}
	if got := read(); got.VerifiedAt != 0 || got.Petname != "My friend <literal>" {
		t.Fatal("accept marked verified", got)
	}
	if err := book.Confirm(ctx, other.NostrPublicKey().Hex(), "wrong", recordTime); !errors.Is(err, ErrSafetyNumber) {
		t.Fatalf("wrong comparison accepted: %v", err)
	}
	if read().VerifiedAt != 0 {
		t.Fatal("failed comparison changed verification")
	}
	number, err := identity.SafetyNumber(owner.NostrPublicKey().Hex(), other.NostrPublicKey().Hex())
	if err != nil {
		t.Fatal(err)
	}
	if err := book.Confirm(ctx, other.NostrPublicKey().Hex(), strings.ReplaceAll(number, " ", ""), recordTime); err != nil {
		t.Fatal(err)
	}
	if err := book.Confirm(ctx, other.NostrPublicKey().Hex(), number, recordTime.Add(time.Second)); err != nil {
		t.Fatal("grouped idempotent comparison", err)
	}
	if err := book.Close(); err != nil {
		t.Fatal(err)
	}
	book, err = Open(ctx, path, owner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = book.Close() }()
	if got := read(); got.VerifiedAt != recordTime.Unix() || got.Petname != "My friend <literal>" {
		t.Fatal("verification lost", got)
	}
	if _, err := book.Accept(ctx, wire, "Renamed", recordTime.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if got := read(); got.VerifiedAt != recordTime.Unix() || got.Petname != "Renamed" {
		t.Fatal("reaccept changed identity trust", got)
	}
	refreshed := testRecord(other, recordTime.Add(time.Minute))
	if _, err := book.Import(ctx, signedRecord(t, other, refreshed), recordTime.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got := read(); got.VerifiedAt != recordTime.Unix() || got.Record.IssuedAt != refreshed.IssuedAt {
		t.Fatal("address refresh changed identity trust", got)
	}
	assertEncryptedFiles(t, path, "My friend <literal>", "Renamed")
}

func TestContactMetadataCorruptionAndOrphansFailClosed(t *testing.T) {
	for _, mutation := range []string{"UPDATE contacts SET payload='broken'", "DELETE FROM records"} {
		t.Run(mutation, func(t *testing.T) {
			ctx := context.Background()
			owner, other := testIdentity(t), testIdentity(t)
			path := filepath.Join(t.TempDir(), "contacts.db")
			book, err := Open(ctx, path, owner)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := book.Accept(ctx, signedRecord(t, other, testRecord(other, recordTime)), "Name", recordTime); err != nil {
				t.Fatal(err)
			}
			if _, err := book.db.ExecContext(ctx, mutation); err != nil {
				t.Fatal(err)
			}
			if _, err := book.Contacts(ctx); !errors.Is(err, ErrStore) {
				t.Fatal("invalid trust metadata exposed", err)
			}
			if err := book.Close(); err != nil {
				t.Fatal(err)
			}
			if reopened, err := Open(ctx, path, owner); !errors.Is(err, ErrStore) {
				if reopened != nil {
					_ = reopened.Close()
				}
				t.Fatal("corrupt contact metadata opened", err)
			}
		})
	}
}

func TestInvalidAcceptDoesNotPersistARecordOrPetname(t *testing.T) {
	ctx := context.Background()
	book, err := Open(ctx, filepath.Join(t.TempDir(), "contacts.db"), testIdentity(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = book.Close() }()
	other := testIdentity(t)
	wire := signedRecord(t, other, testRecord(other, recordTime))
	if _, err := book.Accept(ctx, wire, "bad\nname", recordTime); err == nil {
		t.Fatal("control name accepted")
	}
	if records, err := book.Records(ctx, recordTime); err != nil || len(records) != 0 {
		t.Fatal("partial record after bad petname", err)
	}
	if _, err := book.Accept(ctx, wire, "Friend", recordTime.Add(24*time.Hour)); !errors.Is(err, ErrExpired) {
		t.Fatal("expired accepted", err)
	}
	if contacts, err := book.Contacts(ctx); err != nil || len(contacts) != 0 {
		t.Fatal("partial contact after expiry", err)
	}
	if _, err := book.Accept(ctx, wire, strings.Repeat("ক", MaxPetnameCharacters), recordTime); err != nil {
		t.Fatal("valid Unicode name rejected", err)
	}
	if _, err := book.Accept(ctx, wire, strings.Repeat("a", MaxPetnameCharacters+1), recordTime); !errors.Is(err, ErrContact) {
		t.Fatal("name bound bypassed", err)
	}
}
