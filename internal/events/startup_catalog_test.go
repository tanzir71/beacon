package events

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestStartupAuthenticatesMaximumCatalogWithinExistingReadinessBound(t *testing.T) {
	// This journal fixture uses synthetic metadata IDs, real self encryption and
	// one real committed message. It does not claim 10,000 network deliveries.
	f := newInternetCatalogFixture(t, MaxMessages, policy.Internet().RetryTargets)
	f.stop()
	started := time.Now()
	stop := start(t, f.service) // Preserve the existing five-second readiness bound.
	t.Logf("authenticated %d encrypted journal rows/%d sources before readiness in %s", MaxMessages, policy.Internet().RetryTargets, time.Since(started))
	stop()
	// A corrupt final row must also prevent tentative backfill from committing.
	db, err := sql.Open("sqlite", f.service.options.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), "DELETE FROM giftwraps; UPDATE internet_seen SET record='invalid' WHERE id=(SELECT max(id) FROM internet_seen)"); err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	err = f.service.Run(ctx)
	if !errors.Is(err, ErrStore) || ctx.Err() != nil || f.service.Ready() {
		t.Fatal("corrupt catalog reached readiness, timed out or escaped authentication", err, ctx.Err())
	}
	db, err = sql.Open("sqlite", f.service.options.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var count int
	if err := db.QueryRowContext(t.Context(), "SELECT count(*) FROM giftwraps").Scan(&count); err != nil || count != 0 {
		t.Fatal("invalid final catalog row committed tentative startup backfill", count, err)
	}
}

func TestStartupCatalogRequiresAuthenticatedMessageAssociations(t *testing.T) {
	f := newInternetCatalogFixture(t, 1, 1)
	f.stop()
	db, err := sql.Open("sqlite", f.service.options.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var id, encrypted string
	if err := db.QueryRowContext(t.Context(), "SELECT id,record FROM internet_seen").Scan(&id, &encrypted); err != nil {
		t.Fatal(err)
	}
	original, err := f.service.readInternetSeenRecord(t.Context(), id, f.source, encrypted)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		class    uint8
		deferred bool
		retry    bool
		valid    bool
	}{
		{name: "consumed message", class: internetClassMessage},
		{name: "retry message", class: internetClassMessage, retry: true},
		{name: "deferred receipt", class: internetClassReceipt, deferred: true},
		{name: "unconsumed message", class: internetClassMessage, deferred: true, valid: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record := original
			record.MessageID = "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"
			record.Class, record.Deferred, record.Retry = tc.class, tc.deferred, tc.retry
			encrypted, err := f.service.inventoryEncrypt(t.Context(), record)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.ExecContext(t.Context(), "UPDATE internet_seen SET record=? WHERE id=?", encrypted, id); err != nil {
				t.Fatal(err)
			}
			err = f.service.initialize(t.Context(), db)
			if tc.valid && err != nil || !tc.valid && !errors.Is(err, ErrStore) {
				t.Fatal("startup changed the canonical message association requirement", err)
			}
		})
	}
}
