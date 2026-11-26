package events

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"path/filepath"
	"strconv"
	"testing"

	"fiatjaf.com/nostr/nip17"
)

func TestInternetInventoryIsSourceBoundEncryptedDurableAndPrivate(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	database := filepath.Join(t.TempDir(), "inventory.db")
	s := NewService(Options{Identity: b, DatabasePath: database})
	stop := start(t, s)
	first, second := "wss://history.example/one", "wss://history.example/two"
	_, event, err := nip17.PrepareMessage(t.Context(), "Checkpoint only committed ciphertext", nil, a.Signer(), b.NostrPublicKey(), nil)
	if err != nil {
		t.Fatal(err)
	}
	packet, _ := event.MarshalJSON()
	for range 2 {
		if err := s.ReceiveInternet(t.Context(), first, packet); err != nil {
			t.Fatal(err)
		}
	}
	items, err := s.InternetInventory(t.Context(), first)
	if err != nil || len(items) != 1 || items[0].ID != event.ID || items[0].CreatedAt != event.CreatedAt {
		t.Fatal("verified commit did not produce one exact checkpoint", items, err)
	}
	items[0].ID[0] ^= 1
	if items, err := s.InternetInventory(t.Context(), second); err != nil || len(items) != 0 {
		t.Fatal("one source hid missing work at another", items, err)
	}
	if err := s.ReceiveInternet(t.Context(), second, packet); err != nil {
		t.Fatal(err)
	}
	if err := s.ReceiveInternet(t.Context(), first, []byte("invalid")); err == nil {
		t.Fatal("invalid packet advanced inventory")
	}
	stop()
	wire, err := readStoreFile(database)
	if err != nil || bytes.Contains(wire, []byte(first)) || bytes.Contains(wire, []byte(second)) || bytes.Contains(wire, []byte("beacon/events/internet-seen/v1")) {
		t.Fatal("source/checkpoint metadata left encryption", err)
	}
	restarted := NewService(Options{Identity: b, DatabasePath: database})
	start(t, restarted)
	for _, source := range []string{first, second} {
		items, err := restarted.InternetInventory(t.Context(), source)
		if err != nil || len(items) != 1 || items[0].ID != event.ID || items[0].CreatedAt != event.CreatedAt {
			t.Fatal("restart/source copy lost checkpoint", items, err)
		}
	}
	if len(messages(t, restarted, a)) != 1 {
		t.Fatal("source replay duplicated chat")
	}
}

func TestInternetInventorySourceCapacityRollsBackMessageAndReceipt(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "capacity.db")})
	start(t, s)
	func() {
		invocation, ctx, release, err := s.acquire(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		tx, err := invocation.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		for index := range 256 {
			id := rand.Text()
			record, err := s.inventoryEncrypt(ctx, internetSourceRecord{Marker: internetSourceMarker, ID: id, Endpoint: "wss://history.example/source/" + strconv.Itoa(index)})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO internet_sources(id,record) VALUES(?,?)", id, record); err != nil {
				t.Fatal(err)
			}
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}()
	_, event, err := nip17.PrepareMessage(t.Context(), "Full inventory must not partially deliver", nil, a.Signer(), b.NostrPublicKey(), nil)
	if err != nil {
		t.Fatal(err)
	}
	packet, _ := event.MarshalJSON()
	if err := s.ReceiveInternet(t.Context(), "wss://history.example/new-source", packet); !errors.Is(err, ErrBusy) {
		t.Fatal("source capacity was not enforced", err)
	}
	if len(messages(t, s, a)) != 0 {
		t.Fatal("checkpoint admission failure partially committed chat")
	}
	if pending, err := s.PendingReceipts(t.Context()); err != nil || len(pending) != 0 {
		t.Fatal("checkpoint admission failure partially queued a receipt", err)
	}
}

func TestInternetInventorySourceOnlyStateCannotAcquireANewOwner(t *testing.T) {
	id := newIdentity(t)
	database := filepath.Join(t.TempDir(), "source-owner.db")
	s := NewService(Options{Identity: id, DatabasePath: database})
	stop := start(t, s)
	stop()
	db, err := sql.Open("sqlite", database)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	source := rand.Text()
	record, err := s.inventoryEncrypt(t.Context(), internetSourceRecord{Marker: internetSourceMarker, ID: source, Endpoint: "wss://history.example/private"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), "INSERT INTO internet_sources(id,record) VALUES(?,?)", source, record); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), "DELETE FROM owner"); err != nil {
		t.Fatal(err)
	}
	if err := s.initialize(t.Context(), db); !errors.Is(err, ErrStore) {
		t.Fatal("source-only history was adopted without owner proof", err)
	}
}

func TestInternetInventoryReplaysKnownReceiptIndependentlyAtAnotherSource(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "sender.db")})
	start(t, s)
	r := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "receiver.db")})
	start(t, r)
	if _, err := s.Send(t.Context(), b.NostrPublicKey().Hex(), "Source-specific receipt replay"); err != nil {
		t.Fatal(err)
	}
	packets, err := s.WrappedEvents(t.Context())
	if err != nil || len(packets) != 1 {
		t.Fatal(err)
	}
	receipt, err := r.ReceiveVia(t.Context(), PathInternet, packets[0])
	if err != nil {
		t.Fatal(err)
	}
	first, second := "wss://history.example/first", "wss://history.example/second"
	if err := s.ReceiveInternet(t.Context(), first, receipt); err != nil {
		t.Fatal(err)
	}
	offers, err := s.PendingReceiptCompletions(t.Context())
	if err != nil || len(offers) != 1 {
		t.Fatal(err)
	}
	before := messages(t, s, b)[0]
	invocation, ctx, release, err := s.acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	applied, err := s.updateControlOffer(ctx, invocation, offers[0], true, true)
	release()
	if err != nil || !applied {
		t.Fatal("could not model public terminal acceptance", err)
	}
	if items, err := s.InternetInventory(t.Context(), second); err != nil || len(items) != 0 {
		t.Fatal("another source inherited receipt progress", err)
	}
	if err := s.ReceiveInternet(t.Context(), second, receipt); err != nil {
		t.Fatal(err)
	}
	replay, err := s.PendingReceiptCompletions(t.Context())
	if err != nil || len(replay) != 1 || !bytes.Equal(replay[0].Payload, offers[0].Payload) {
		t.Fatal("new source did not rearm the same terminal", err)
	}
	after := messages(t, s, b)[0]
	if after.ConfirmedAt != before.ConfirmedAt || len(after.Receipts) != 1 {
		t.Fatal("source replay changed first delivery evidence")
	}
}

func TestInternetInventoryRefusesWrongOwnerCorruptRecordsAndOrphanSources(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	database := filepath.Join(t.TempDir(), "inventory.db")
	s := NewService(Options{Identity: b, DatabasePath: database})
	stop := start(t, s)
	_, event, err := nip17.PrepareMessage(t.Context(), "Authenticate checkpoint indices", nil, a.Signer(), b.NostrPublicKey(), nil)
	if err != nil {
		t.Fatal(err)
	}
	packet, _ := event.MarshalJSON()
	if err := s.ReceiveInternet(t.Context(), "wss://history.example/inbox", packet); err != nil {
		t.Fatal(err)
	}
	stop()
	db, err := sql.Open("sqlite", database)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if err := NewService(Options{Identity: newIdentity(t)}).initialize(context.Background(), db); !errors.Is(err, ErrStore) {
		t.Fatal("wrong key opened inventory", err)
	}
	if _, err := db.ExecContext(t.Context(), "UPDATE internet_seen SET source='orphan'"); err != nil {
		t.Fatal(err)
	}
	if err := s.initialize(t.Context(), db); !errors.Is(err, ErrStore) {
		t.Fatal("orphan/changed source index accepted", err)
	}
}
