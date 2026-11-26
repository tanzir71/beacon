package events

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/links/policy"
)

// This is an encrypted journal/storage fixture, not a claim of 10,000 network
// deliveries. Synthetic outer IDs use real self encryption and a real committed
// message anchor; every source/row obeys the persisted format and count bounds.
type internetCatalogFixture struct {
	service                  *Service
	scope                    *invocation
	endpoint, source, anchor string
	stop                     func()
}

func newInternetCatalogFixture(t *testing.T, rowCount, sourceCount int) internetCatalogFixture {
	t.Helper()
	a, b := newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "catalog.db")})
	stop := start(t, s)
	if err := s.ReceiveWrapped(t.Context(), prepare(t, a, b, "committed catalog anchor")); err != nil {
		t.Fatal(err)
	}
	anchor := messages(t, s, a)[0].ID
	scope, ctx, release, err := s.acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	tx, err := scope.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	const endpoint = "wss://catalog.example/source/0"
	var source string
	for index := range sourceCount {
		id := rand.Text()
		if index == 0 {
			source = id
		}
		record, err := s.inventoryEncrypt(ctx, internetSourceRecord{Marker: internetSourceMarker, ID: id, Endpoint: fmt.Sprintf("wss://catalog.example/source/%d", index)})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO internet_sources(id,record) VALUES(?,?)", id, record); err != nil {
			t.Fatal(err)
		}
	}
	for index := range rowCount {
		id := fmt.Sprintf("%064x", index+1)
		value := internetSeenRecord{Marker: internetSeenMarker, Source: source, ID: id, MessageID: anchor, CreatedAt: nostr.Timestamp(100 + index%7), Class: internetClassMessage, Deferred: index == rowCount-1}
		record, err := s.inventoryEncrypt(ctx, value)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO internet_seen(id,source,record) VALUES(?,?,?)", id, source, record); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return internetCatalogFixture{s, scope, endpoint, source, anchor, stop}
}

func TestInternetRecoverySnapshotLoadsMaximumCatalogAlongsideThreeSourcesAndSend(t *testing.T) {
	f := newInternetCatalogFixture(t, MaxMessages, policy.Internet().RetryTargets)
	s, scope, endpoint := f.service, f.scope, f.endpoint
	started := time.Now()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	type snapshot struct {
		source int
		items  []InternetInventoryItem
		err    error
	}
	results := make(chan snapshot, 4)
	launched, joined := 0, 0
	t.Cleanup(func() {
		cancel()
		for joined < launched {
			select {
			case <-results:
				joined++
			case <-time.After(5 * time.Second):
				t.Error("catalog readers did not join cancellation")
				return
			}
		}
	})
	launch := func(source int, url string) {
		launched++
		go func() {
			items, err := s.internetRecoverySnapshot(ctx, url, scope)
			results <- snapshot{source, items, err}
		}()
	}
	launch(0, endpoint)
	eventually(t, func() bool { return scope.db.Stats().InUse == 1 })
	for source := 1; source < 4; source++ {
		launch(source, fmt.Sprintf("wss://catalog.example/source/%d", source))
	}
	op, stop := internetOperation(ctx)
	message, err := s.Send(op, newIdentity(t).NostrPublicKey().Hex(), "send while four source catalogs contend")
	stop()
	if err != nil || message.Status != "queued" {
		t.Fatal("catalog enumeration starved a real durable Send", message, err)
	}
	var items []InternetInventoryItem
	for joined < launched {
		select {
		case result := <-results:
			joined++
			if result.err != nil || result.source != 0 && len(result.items) != 0 {
				t.Fatal("source snapshot failed or crossed a source boundary", result.source, len(result.items), result.err)
			}
			if result.source == 0 {
				items = result.items
			}
		case <-ctx.Done():
			t.Fatal("catalog readers exceeded their owner lifetime", ctx.Err())
		}
	}
	if len(items) != MaxMessages {
		t.Fatal("maximum encrypted snapshot lost rows", len(items))
	}
	for index, item := range items {
		if item.ID.Hex() != fmt.Sprintf("%064x", index+1) || item.CreatedAt != nostr.Timestamp(100+index%7) || item.deferred != (index == MaxMessages-1) {
			t.Fatal("bounded snapshot lost authenticated order/state", index, item)
		}
	}
	t.Logf("loaded all %d encrypted journal rows and %d source records in %s", len(items), policy.Internet().RetryTargets, time.Since(started))
	// The row ceiling is global, including unrelated sources. A focused source
	// snapshot must not silently accept an over-capacity persisted catalog.
	var otherSource string
	if err := scope.db.QueryRowContext(ctx, "SELECT id FROM internet_sources WHERE id<>? LIMIT 1", f.source).Scan(&otherSource); err != nil {
		t.Fatal(err)
	}
	if _, err := scope.db.ExecContext(ctx, "INSERT INTO internet_seen(id,source,record) VALUES(?,?,?)", fmt.Sprintf("%064x", MaxMessages+1), otherSource, "invalid"); err != nil {
		t.Fatal(err)
	}
	items, err = s.internetRecoverySnapshot(ctx, endpoint, scope)
	if !errors.Is(err, ErrStore) || items != nil {
		t.Fatal("source snapshot ignored the global catalog ceiling", len(items), err)
	}
}

func TestInternetRecoveryCatalogRejectsCorruptionWithoutReturningAPrefix(t *testing.T) {
	f := newInternetCatalogFixture(t, internetInventoryPageSize+1, 1)
	for _, mutation := range []struct{ query, selector string }{
		{"UPDATE internet_seen SET id='' WHERE id=(SELECT min(id) FROM internet_seen)", "SELECT id,record FROM internet_seen ORDER BY id LIMIT 1"},
		{"UPDATE internet_seen SET record='invalid' WHERE id=(SELECT max(id) FROM internet_seen)", "SELECT id,record FROM internet_seen ORDER BY id DESC LIMIT 1"},
	} {
		tx, err := f.scope.db.BeginTx(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		// Save/restore the selected row without leaving a transaction open while
		// the real snapshot runs on the store's sole connection.
		var id, record string
		if err := tx.QueryRowContext(t.Context(), mutation.selector).Scan(&id, &record); err != nil {
			_ = tx.Rollback()
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(t.Context(), mutation.query); err != nil {
			_ = tx.Rollback()
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		items, err := f.service.internetRecoverySnapshot(t.Context(), f.endpoint, f.scope)
		if !errors.Is(err, ErrStore) || items != nil {
			t.Fatal("corrupt catalog yielded a successful prefix", len(items), err)
		}
		if _, err := f.scope.db.ExecContext(t.Context(), "DELETE FROM internet_seen WHERE id='' OR id=?", id); err != nil {
			t.Fatal(err)
		}
		if _, err := f.scope.db.ExecContext(t.Context(), "INSERT INTO internet_seen(id,source,record) VALUES(?,?,?)", id, f.source, record); err != nil {
			t.Fatal(err)
		}
	}
}

func TestInternetRecoveryCatalogCursorFencesGrowthAndRetainsNoLease(t *testing.T) {
	f := newInternetCatalogFixture(t, 3, 1)
	cursor, err := f.service.beginInternetInventory(t.Context(), f.endpoint, f.scope)
	if err != nil {
		t.Fatal(err)
	}
	op, cancel := internetOperation(t.Context())
	conn, err := f.scope.db.Conn(op)
	if err != nil {
		cancel()
		t.Fatal("idle cursor retained the only SQL connection", err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	cancel()
	if len(f.scope.slots) != 0 {
		t.Fatal("idle cursor retained a request slot")
	}
	id := fmt.Sprintf("%064x", 4)
	record, err := f.service.inventoryEncrypt(t.Context(), internetSeenRecord{Marker: internetSeenMarker, Source: f.source, ID: id, MessageID: f.anchor, CreatedAt: 200, Class: internetClassMessage})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.scope.db.ExecContext(t.Context(), "INSERT INTO internet_seen(id,source,record) VALUES(?,?,?)", id, f.source, record); err != nil {
		t.Fatal(err)
	}
	page, err := f.service.nextInternetInventory(t.Context(), cursor)
	if err != nil || len(page) != 3 || !cursor.done {
		t.Fatal("cursor chased rows beyond its original upper fence", len(page), err)
	}
	items, err := f.service.internetRecoverySnapshot(t.Context(), f.endpoint, f.scope)
	if err != nil || len(items) != 4 || items[3].ID.Hex() != id {
		t.Fatal("next snapshot lost newly committed work", len(items), err)
	}
	// A finished cursor must still reject a replacement Run, even when it uses
	// the same database, identity and persisted opaque source identifier.
	f.stop()
	start(t, f.service)
	if items, err := f.service.nextInternetInventory(t.Context(), cursor); !errors.Is(err, ErrUnavailable) || items != nil {
		t.Fatal("retired cursor entered a replacement store", items, err)
	}
}

func TestInternetRecoveryCatalogCancellationDoesNotAdvanceCursor(t *testing.T) {
	f := newInternetCatalogFixture(t, 3, 1)
	cursor, err := f.service.beginInternetInventory(t.Context(), f.endpoint, f.scope)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if items, err := f.service.nextInternetInventory(ctx, cursor); err == nil || items != nil || cursor.count != 0 || cursor.after != "" {
		t.Fatal("canceled page returned or advanced unauthenticated data", items, err, cursor)
	}
	items, err := f.service.nextInternetInventory(t.Context(), cursor)
	if err != nil || len(items) != 3 {
		t.Fatal("canceled reader poisoned a later admitted operation", len(items), err)
	}
}
