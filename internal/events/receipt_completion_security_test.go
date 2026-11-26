package events

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip17"
	"github.com/tanzir71/beacon/internal/identity"
)

func completionPacket(t *testing.T, author, recipient *identity.Identity, body receiptCompletionBody, mutate func(*receiptCompletionBody, *nostr.Tags)) []byte {
	t.Helper()
	tags := nostr.Tags{{"d", receiptCompletionMarker}, {"e", body.MessageID}}
	if mutate != nil {
		mutate(&body, &tags)
	}
	content, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	_, wrap, err := nip17.PrepareMessage(t.Context(), string(content), tags, author.Signer(), recipient.NostrPublicKey(), nil)
	if err != nil {
		t.Fatal(err)
	}
	packet, err := json.Marshal(wrap)
	if err != nil {
		t.Fatal(err)
	}
	return packet
}

func TestReceiptCompletionRejectsUnrelatedAuthorsPacketsLanesAndVersions(t *testing.T) {
	a, b, stranger := newIdentity(t), newIdentity(t), newIdentity(t)
	sender := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "a.db")})
	start(t, sender)
	receiver := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	start(t, receiver)
	m, err := sender.Send(t.Context(), b.NostrPublicKey().Hex(), "Bind the exact receipt, original sender and lane")
	if err != nil {
		t.Fatal(err)
	}
	packets, err := sender.WrappedEvents(t.Context())
	if err != nil || len(packets) != 1 {
		t.Fatal(err)
	}
	receipt, err := receiver.ReceiveVia(t.Context(), PathInternet, packets[0])
	if err != nil {
		t.Fatal(err)
	}
	var outer nostr.Event
	if err := json.Unmarshal(receipt, &outer); err != nil {
		t.Fatal(err)
	}
	body := receiptCompletionBody{Version: 1, MessageID: m.ID, ReceiptID: outer.ID.Hex(), Arrival: PathInternet}
	for _, mode := range []string{"author", "recipient", "message", "packet", "lane", "version", "duplicate-tag", "unknown-marker"} {
		t.Run(mode, func(t *testing.T) {
			author, recipient := a, b
			if mode == "author" {
				author = stranger
			}
			if mode == "recipient" {
				recipient = stranger
			}
			packet := completionPacket(t, author, recipient, body, func(value *receiptCompletionBody, tags *nostr.Tags) {
				switch mode {
				case "message":
					value.MessageID = strings.Repeat("f", 64)
					(*tags)[1][1] = value.MessageID
				case "packet":
					value.ReceiptID = strings.Repeat("e", 64)
				case "lane":
					value.Arrival = PathBeacon
				case "version":
					value.Version = 2
				case "duplicate-tag":
					*tags = append(*tags, nostr.Tag{"d", receiptCompletionMarker})
				case "unknown-marker":
					(*tags)[0][1] = "beacon/receipt/consumed/v2"
				}
			})
			if _, err := receiver.ReceiveVia(t.Context(), PathInternet, packet); err == nil {
				t.Fatal("unrelated or malformed proof retired return")
			}
			pending, err := receiver.PendingReceipts(t.Context())
			if err != nil || len(pending) != 1 {
				t.Fatal("rejected proof mutated queue", err)
			}
			if len(messages(t, receiver, a)) != 1 {
				t.Fatal("reserved control leaked into chat")
			}
		})
	}
	if reply, err := receiver.ReceiveVia(t.Context(), PathInternet, completionPacket(t, a, b, body, nil)); err != nil || len(reply) != 0 {
		t.Fatal("valid proof refused or generated another control", err)
	}
	if pending, err := receiver.PendingReceipts(t.Context()); err != nil || len(pending) != 0 {
		t.Fatal("valid proof did not retire return", err)
	}
}

func TestReceiptCompletionCapacityRollsBackDeliveryEvidence(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	sender := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "a.db")})
	start(t, sender)
	receiver := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	start(t, receiver)
	first, err := sender.Send(t.Context(), b.NostrPublicKey().Hex(), "Fill terminal queue")
	if err != nil {
		t.Fatal(err)
	}
	packets, err := sender.WrappedEvents(t.Context())
	if err != nil || len(packets) != 1 {
		t.Fatal(err)
	}
	receipt, err := receiver.ReceiveVia(t.Context(), PathInternet, packets[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sender.ReceiveVia(t.Context(), PathInternet, receipt); err != nil {
		t.Fatal(err)
	}
	tx, err := sender.active.db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	value, err := sender.readControlOutbox(t.Context(), tx, first.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	for index := 1; index < MaxQueued; index++ {
		copyValue := value
		copyValue.MessageID = fmt.Sprintf("%064x", index)
		if err := sender.writeControlOutbox(t.Context(), tx, copyValue, true); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	second, err := sender.Send(t.Context(), b.NostrPublicKey().Hex(), "No partial delivered state without replayable completion")
	if err != nil {
		t.Fatal(err)
	}
	packets, err = sender.WrappedEvents(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var next []byte
	for _, packet := range packets {
		var wrap nostr.Event
		if err := json.Unmarshal(packet, &wrap); err != nil {
			t.Fatal(err)
		}
		rumor, err := receiver.unwrap(t.Context(), wrap)
		if err != nil {
			t.Fatal(err)
		}
		if rumor.ID.Hex() == second.ID {
			next = packet
			break
		}
	}
	if len(next) == 0 {
		t.Fatal("second envelope missing")
	}
	receipt, err = receiver.ReceiveVia(t.Context(), PathInternet, next)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sender.ReceiveVia(t.Context(), PathInternet, receipt); !errors.Is(err, ErrBusy) {
		t.Fatal("terminal capacity ignored", err)
	}
	for _, message := range messages(t, sender, b) {
		if message.ID == second.ID && (message.Status != "queued" || len(message.Receipts) != 0) {
			t.Fatal("failed terminal admission partially confirmed delivery", message)
		}
	}
}

func TestReceiptCompletionStoreAuthenticatesIndicesOwnerAndBindings(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	database := filepath.Join(t.TempDir(), "a.db")
	sender := NewService(Options{Identity: a, DatabasePath: database})
	stop := start(t, sender)
	receiver := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	start(t, receiver)
	if _, err := sender.Send(t.Context(), b.NostrPublicKey().Hex(), "Authenticate terminal replay metadata"); err != nil {
		t.Fatal(err)
	}
	packets, err := sender.WrappedEvents(t.Context())
	if err != nil || len(packets) != 1 {
		t.Fatal(err)
	}
	receipt, err := receiver.ReceiveVia(t.Context(), PathInternet, packets[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sender.ReceiveVia(t.Context(), PathInternet, receipt); err != nil {
		t.Fatal(err)
	}
	stop()
	db, err := sql.Open("sqlite", database)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	var id, record, proof string
	var pending int
	var next int64
	if err := db.QueryRowContext(t.Context(), "SELECT id,record,pending,next FROM receipt_completions").Scan(&id, &record, &pending, &next); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(t.Context(), "SELECT proof FROM owner WHERE singleton=1").Scan(&proof); err != nil {
		t.Fatal(err)
	}
	for _, mutation := range []string{"UPDATE receipt_completions SET pending=0", "UPDATE receipt_completions SET next=next+1", "UPDATE receipt_completions SET record='corrupt'", "DELETE FROM owner"} {
		if _, err := db.ExecContext(t.Context(), mutation); err != nil {
			t.Fatal(err)
		}
		if err := sender.initialize(t.Context(), db); !errors.Is(err, ErrStore) {
			t.Fatal("corrupt terminal state accepted", mutation, err)
		}
		if _, err := db.ExecContext(t.Context(), "UPDATE receipt_completions SET record=?,pending=?,next=? WHERE id=?", record, pending, next, id); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(t.Context(), "INSERT OR REPLACE INTO owner(singleton,proof) VALUES(1,?)", proof); err != nil {
			t.Fatal(err)
		}
	}
	wrong := NewService(Options{Identity: newIdentity(t)})
	if err := wrong.initialize(context.Background(), db); !errors.Is(err, ErrStore) {
		t.Fatal("another key opened terminal queue", err)
	}
}

func TestReceiptCompletionUpgradePreservesLegacyReceiptEvidence(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	database := filepath.Join(t.TempDir(), "legacy.db")
	sender := NewService(Options{Identity: a, DatabasePath: database})
	stop := start(t, sender)
	m, err := sender.Send(t.Context(), b.NostrPublicKey().Hex(), "Existing delivered evidence survives the new terminal table")
	if err != nil {
		t.Fatal(err)
	}
	if err := sender.ReceiveWrapped(t.Context(), receiptPacket(t, b, a, m.ID, PathInternet, nil)); err != nil {
		t.Fatal(err)
	}
	before := messages(t, sender, b)[0]
	stop()
	db, err := sql.Open("sqlite", database)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), "DROP TABLE receipt_completions"); err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	restarted := NewService(Options{Identity: a, DatabasePath: database})
	start(t, restarted)
	after := messages(t, restarted, b)[0]
	if after.ID != before.ID || after.Status != before.Status || after.ConfirmedAt != before.ConfirmedAt || len(after.Receipts) != 1 || after.Receipts[0] != before.Receipts[0] {
		t.Fatal("upgrade changed authenticated arrival evidence")
	}
	if pending, err := restarted.PendingReceiptCompletions(t.Context()); err != nil || len(pending) != 0 {
		t.Fatal("legacy migration manufactured new pending controls", err)
	}
}
