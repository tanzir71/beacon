package events

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/app/delivery"
)

func TestReceiptOutboxReturnsAfterRestartWithoutOriginalReplay(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	sender := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "a.db")})
	start(t, sender)
	sent, err := sender.Send(t.Context(), b.NostrPublicKey().Hex(), "Crash between storing a message and returning its receipt")
	if err != nil {
		t.Fatal(err)
	}
	wraps, err := sender.WrappedEvents(t.Context())
	if err != nil || len(wraps) != 1 {
		t.Fatal(wraps, err)
	}
	packet := wraps[0]
	database := filepath.Join(t.TempDir(), "b.db")
	receiver := NewService(Options{Identity: b, DatabasePath: database})
	stop := start(t, receiver)
	receipt, err := receiver.ReceiveVia(t.Context(), PathInternet, packet)
	if err != nil {
		t.Fatal(err)
	}
	pending, err := receiver.PendingReceipts(t.Context())
	if err != nil || len(pending) != 1 || !bytes.Equal(pending[0].Payload, receipt) || pending[0].Recipient != a.NostrPublicKey().Hex() {
		t.Fatal("receipt was not queued with message", pending, err)
	}
	stop()
	store, err := readStoreFile(database)
	if err != nil || bytes.Contains(store, []byte(sent.Body)) || bytes.Contains(store, receipt) || bytes.Contains(store, []byte(receiptOutboxMarker)) {
		t.Fatal("receipt outbox left private data unencrypted", err)
	}
	var offers atomic.Int32
	restarted := NewService(Options{Identity: b, DatabasePath: database, Deliver: func(ctx context.Context, recipient string, payload []byte) error {
		offers.Add(1)
		if recipient != a.NostrPublicKey().Hex() || !bytes.Equal(payload, receipt) {
			return errors.New("outbox changed the signed packet")
		}
		return sender.Receive(ctx, b.NostrPublicKey().Hex(), payload)
	}})
	start(t, restarted)
	eventually(t, func() bool { return messages(t, sender, b)[0].Status == "delivered" })
	eventually(t, func() bool {
		values, err := restarted.PendingReceipts(t.Context())
		return err == nil && len(values) == 0
	})
	if offers.Load() != 1 || len(messages(t, restarted, a)) != 1 || len(messages(t, sender, b)) != 1 {
		t.Fatal("receipt retry created duplicate messages or unnecessary offers")
	}
	if got := messages(t, sender, b)[0]; got.ID != sent.ID || got.FirstPath != PathInternet {
		t.Fatal("return path overwrote original arrival lane", got)
	}
}

func TestReceiptOutboxAdmissionBoundsAndRollback(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	start(t, s)
	packet := prepare(t, a, b, "Full return queue must not acknowledge another message")
	for _, kind := range []PathKind{PathBeacon, PathBeaconMailbox, PathInternet, PathInternetMailbox} {
		if _, err := s.ReceiveVia(t.Context(), kind, packet); err != nil {
			t.Fatal(err)
		}
	}
	values, err := s.PendingReceipts(t.Context())
	if err != nil || len(values) != 4 {
		t.Fatal(values, err)
	}
	// Bulk encrypted storage fixtures exercise admission without thousands of
	// redundant SDK signatures. Real binding/crypto/restart use the tests above.
	tx, err := s.active.db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	value, err := s.readReceiptOutbox(t.Context(), tx, values[0].id)
	if err != nil {
		t.Fatal(err)
	}
	for index := 1; index < MaxQueued/MaxDeliveryPaths; index++ {
		copyValue := value
		copyValue.MessageID = fmt.Sprintf("%064x", index)
		if err := s.writeReceiptOutbox(t.Context(), tx, copyValue); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReceiveVia(t.Context(), PathInternet, prepare(t, a, b, "Overflow must roll back")); !errors.Is(err, ErrBusy) {
		t.Fatal("receipt capacity not enforced", err)
	}
	if len(messages(t, s, a)) != 1 {
		t.Fatal("overflow committed a message without its receipt")
	}
	if _, err := s.ReceiveVia(t.Context(), PathInternet, packet); err != nil {
		t.Fatal("duplicate consumed another queue slot", err)
	}
	if got, err := s.PendingReceipts(t.Context()); err != nil || len(got) != QueryLimit {
		t.Fatal("queue snapshot is not bounded", len(got), err)
	}
}

func TestReceiptOutboxRejectsCorruptIndicesOwnershipAndOrphans(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	stop := start(t, s)
	if _, err := s.ReceiveVia(t.Context(), PathInternet, prepare(t, a, b, "Authenticate the queued return and its indices")); err != nil {
		t.Fatal(err)
	}
	stop()
	db, err := sql.Open("sqlite", s.options.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	var id, record, proof string
	var pending int
	var next int64
	if err := db.QueryRowContext(t.Context(), "SELECT id,record,pending,next FROM receipt_outbox").Scan(&id, &record, &pending, &next); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(t.Context(), "SELECT proof FROM owner WHERE singleton=1").Scan(&proof); err != nil {
		t.Fatal(err)
	}
	for _, mutation := range []string{
		"UPDATE receipt_outbox SET pending=0",
		"UPDATE receipt_outbox SET next=next+1",
		"UPDATE receipt_outbox SET record='corrupt'",
		"DELETE FROM owner",
	} {
		if _, err := db.ExecContext(t.Context(), mutation); err != nil {
			t.Fatal(err)
		}
		if err := s.initialize(t.Context(), db); !errors.Is(err, ErrStore) {
			t.Fatal("corrupt outbox accepted", mutation, err)
		}
		if _, err := db.ExecContext(t.Context(), "UPDATE receipt_outbox SET record=?,pending=?,next=? WHERE id=?", record, pending, next, id); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(t.Context(), "INSERT OR REPLACE INTO owner(singleton,proof) VALUES(1,?)", proof); err != nil {
			t.Fatal(err)
		}
	}
	wrong := NewService(Options{Identity: newIdentity(t)})
	if err := wrong.initialize(t.Context(), db); !errors.Is(err, ErrStore) {
		t.Fatal("another identity opened receipt outbox", err)
	}
	if _, err := db.ExecContext(t.Context(), "DELETE FROM messages"); err != nil {
		t.Fatal(err)
	}
	if err := s.initialize(t.Context(), db); !errors.Is(err, ErrStore) {
		t.Fatal("orphan receipt opened", err)
	}
}

func TestReceiptOutboxMaximumEncodingAndCancellationJoin(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	value := receiptOutbox{Marker: receiptOutboxMarker, MessageID: strings.Repeat("a", 64), Recipient: a.NostrPublicKey().Hex()}
	for _, kind := range []PathKind{PathBeacon, PathBeaconMailbox, PathInternet, PathInternetMailbox} {
		value.Returns = append(value.Returns, receiptReturn{Kind: kind, Packet: bytes.Repeat([]byte{'x'}, maxReceiptPacketBytes), Generation: math.MaxInt64, Pending: true, Next: math.MaxInt64})
	}
	plain, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	encrypted, err := b.Signer().Encrypt(t.Context(), string(plain), b.NostrPublicKey())
	if err != nil || len(encrypted) > maxRecordBytes {
		t.Fatal("receipt storage weakened record bound", len(encrypted), err)
	}
	started, joined := make(chan struct{}), make(chan struct{})
	s := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db"), Deliver: func(ctx context.Context, _ string, _ []byte) error {
		close(started)
		defer close(joined)
		<-ctx.Done()
		return ctx.Err()
	}})
	stop := start(t, s)
	if _, err := s.ReceiveVia(t.Context(), PathInternet, prepare(t, a, b, "Cancellation retains its reserved receipt retry")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("receipt callback not started")
	}
	stop()
	select {
	case <-joined:
	default:
		t.Fatal("receipt callback survived Run")
	}
	restarted := NewService(Options{Identity: b, DatabasePath: s.options.DatabasePath})
	start(t, restarted)
	values, err := restarted.PendingReceipts(t.Context())
	if err != nil || len(values) != 1 || values[0].NextAttemptAt <= 0 {
		t.Fatal("interrupted receipt lost retry reservation", values, err)
	}
}

func TestReceiptOutboxReplaysCanonicalPacketAndRefusesStaleCompletion(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	stop := start(t, s)
	packet := prepare(t, a, b, "A stale completion must not erase a newer return request")
	first, err := s.ReceiveVia(t.Context(), PathInternetMailbox, packet)
	if err != nil {
		t.Fatal(err)
	}
	old, err := s.PendingReceipts(t.Context())
	if err != nil || len(old) != 1 {
		t.Fatal(old, err)
	}
	old[0].Payload[0] = '!'
	current, err := s.PendingReceipts(t.Context())
	if err != nil || len(current) != 1 || !bytes.Equal(current[0].Payload, first) {
		t.Fatal("queue snapshot shared mutable packet bytes", err)
	}
	second, err := s.ReceiveVia(t.Context(), PathInternetMailbox, packet)
	if err != nil || !bytes.Equal(first, second) {
		t.Fatal("duplicate regenerated different ciphertext", err)
	}
	if applied, err := s.AcknowledgeReceipt(t.Context(), old[0]); err != nil || applied {
		t.Fatal("stale acknowledgement cleared replay", applied, err)
	}
	latest, err := s.PendingReceipts(t.Context())
	if err != nil || len(latest) != 1 {
		t.Fatal(latest, err)
	}
	if applied, err := s.AcknowledgeReceipt(t.Context(), latest[0]); err != nil || !applied {
		t.Fatal("current acknowledgement refused", applied, err)
	}
	if applied, err := s.AcknowledgeReceipt(t.Context(), latest[0]); err != nil || applied {
		t.Fatal("duplicate acknowledgement changed state", applied, err)
	}
	third, err := s.ReceiveVia(t.Context(), PathInternetMailbox, packet)
	if err != nil || !bytes.Equal(first, third) {
		t.Fatal("completed receipt could not be reoffered", err)
	}
	if _, err := s.ReceiveVia(t.Context(), PathBeacon, packet); err != nil {
		t.Fatal(err)
	}
	laneOffers, err := s.PendingReceipts(t.Context())
	if err != nil || len(laneOffers) != 2 {
		t.Fatal("second receipt lane missing", err)
	}
	changed := laneOffers[0]
	changed.Kind = laneOffers[1].Kind
	if applied, err := s.AcknowledgeReceipt(t.Context(), changed); !errors.Is(err, ErrStore) || applied {
		t.Fatal("mutable lane changed completion lease", applied, err)
	}
	stop()
	start(t, s)
	if _, err := s.AcknowledgeReceipt(t.Context(), latest[0]); !errors.Is(err, ErrUnavailable) {
		t.Fatal("prior invocation lease was accepted", err)
	}
}

func TestReceiptOutboxCommitRollsBackMessageAndAcceptanceIsNotAcknowledgement(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	var calls atomic.Int32
	s := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db"), Paths: func(context.Context, string) ([]DeliveryPath, error) {
		return []DeliveryPath{{Kind: PathInternet, Deliver: func(context.Context, string, []byte) (DeliveryResult, error) {
			calls.Add(1)
			return DeliveryResult{Accepted: true}, nil
		}}}, nil
	}})
	start(t, s)
	if _, err := s.active.db.ExecContext(t.Context(), `CREATE TRIGGER reject_receipt BEFORE INSERT ON receipt_outbox BEGIN SELECT RAISE(ABORT,'full'); END`); err != nil {
		t.Fatal(err)
	}
	if receipt, err := s.ReceiveVia(t.Context(), PathInternet, prepare(t, a, b, "Do not commit without a durable receipt")); err == nil || len(receipt) != 0 {
		t.Fatal("receipt escaped failed transaction", len(receipt), err)
	}
	if len(messages(t, s, a)) != 0 {
		t.Fatal("message survived receipt transaction rollback")
	}
	if _, err := s.active.db.ExecContext(t.Context(), "DROP TRIGGER reject_receipt"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReceiveVia(t.Context(), PathInternet, prepare(t, a, b, "Forwarding acceptance does not consume the receipt")); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { return calls.Load() > 0 })
	pending, err := s.PendingReceipts(t.Context())
	if err != nil || len(pending) != 1 {
		t.Fatal("forwarding acceptance erased receipt", pending, err)
	}
}

func TestReceiptOutboxPolicyFiltersReturnOffers(t *testing.T) {
	for _, policy := range []delivery.Policy{{Mode: "beacon"}, {Mode: "internet"}, {Mode: "beacon", MailboxOnly: true}} {
		t.Run(policy.Mode+map[bool]string{true: "-mailbox"}[policy.MailboxOnly], func(t *testing.T) {
			a, b := newIdentity(t), newIdentity(t)
			var beacon, internet, mailbox atomic.Int32
			s := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db"), Policy: func() delivery.Policy { return policy }, Paths: func(context.Context, string) ([]DeliveryPath, error) {
				return []DeliveryPath{
					{Kind: PathBeacon, Deliver: func(context.Context, string, []byte) (DeliveryResult, error) {
						beacon.Add(1)
						return DeliveryResult{Accepted: true}, nil
					}},
					{Kind: PathInternet, Deliver: func(context.Context, string, []byte) (DeliveryResult, error) {
						internet.Add(1)
						return DeliveryResult{Accepted: true}, nil
					}},
					{Kind: PathBeaconMailbox, Deliver: func(context.Context, string, []byte) (DeliveryResult, error) {
						mailbox.Add(1)
						return DeliveryResult{Accepted: true}, nil
					}},
				}, nil
			}})
			start(t, s)
			if _, err := s.ReceiveVia(t.Context(), PathInternet, prepare(t, a, b, "Policy also applies to returning receipts")); err != nil {
				t.Fatal(err)
			}
			eventually(t, func() bool { return beacon.Load()+internet.Load()+mailbox.Load() > 0 })
			if !policy.Allows("beacon", false) && beacon.Load() != 0 || !policy.Allows("internet", false) && internet.Load() != 0 || !policy.Allows("beacon", true) && mailbox.Load() != 0 {
				t.Fatal("forbidden receipt offer", policy, beacon.Load(), internet.Load(), mailbox.Load())
			}
		})
	}
}
