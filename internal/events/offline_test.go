package events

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
)

func offlinePackets(t *testing.T, s *Service, count int) [][]byte {
	t.Helper()
	packets, err := s.OfflineEvents(t.Context())
	if err != nil || len(packets) != count {
		t.Fatalf("complete offline snapshot: got %d, want %d: %v", len(packets), count, err)
	}
	previous := ""
	for _, packet := range packets {
		var wrap nostr.Event
		if json.Unmarshal(packet, &wrap) != nil || wrap.Kind != nostr.KindGiftWrap || wrap.ID != wrap.GetID() || wrap.ID.Hex() <= previous {
			t.Fatal("snapshot is not distinct, ordered gift-wrap ciphertext")
		}
		previous = wrap.ID.Hex()
	}
	return packets
}

func TestOfflineEventsIncludesAllThreeFullQueuesWithoutRetiringWork(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	sender := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "a.db")})
	receiver := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	stopSender := start(t, sender)
	start(t, receiver)
	const privateBody = "private-offline-queue-body-946253"
	// Every original is a distinct real SDK rumor/seal/envelope, not a copied
	// storage row. The adapters are absent: no transport can consume these queues.
	for index := range MaxQueued {
		if _, err := sender.Send(t.Context(), b.NostrPublicKey().Hex(), fmt.Sprintf("%s delivered %d", privateBody, index)); err != nil {
			t.Fatal(err)
		}
	}
	originals := offlinePackets(t, sender, MaxQueued)
	public, err := sender.WrappedEvents(t.Context())
	if err != nil || len(public) != QueryLimit || QueryLimit >= MaxQueued {
		t.Fatal("public view no longer exercises truncation", len(public), err)
	}
	for _, packet := range originals {
		if _, err := receiver.ReceiveVia(t.Context(), PathInternet, packet); err != nil {
			t.Fatal(err)
		}
	}
	receipts := offlinePackets(t, receiver, MaxQueued)
	for _, packet := range receipts {
		if _, err := sender.ReceiveVia(t.Context(), PathInternet, packet); err != nil {
			t.Fatal(err)
		}
	}
	completions := offlinePackets(t, sender, MaxQueued)
	// Fill the other two sender queues too: incoming originals produce receipt
	// returns, while new outgoing originals must remain queued until consumption.
	for index := range MaxQueued {
		if _, err := receiver.Send(t.Context(), a.NostrPublicKey().Hex(), fmt.Sprintf("%s incoming %d", privateBody, index)); err != nil {
			t.Fatal(err)
		}
	}
	// The receiver also retains its original receipt returns; select only packets
	// addressed to A that A has not consumed. Replaying receipts is safe but would
	// obscure the exact full-queue fixture we intend to exercise here.
	rows, err := receiver.active.db.QueryContext(t.Context(), "SELECT wrapped FROM messages WHERE outgoing=1 AND status='queued' ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	var incoming [][]byte
	for rows.Next() {
		var packet []byte
		if err := rows.Scan(&packet); err != nil {
			t.Fatal(err)
		}
		incoming = append(incoming, packet)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	for _, packet := range incoming {
		if _, err := sender.ReceiveVia(t.Context(), PathInternet, packet); err != nil {
			t.Fatal(err)
		}
	}
	for index := range MaxQueued {
		if _, err := sender.Send(t.Context(), b.NostrPublicKey().Hex(), fmt.Sprintf("%s still queued %d", privateBody, index)); err != nil {
			t.Fatal(err)
		}
	}
	// USB transport is independent of live retry schedules. Even returns deferred
	// until tomorrow must be present, without claiming or advancing their leases.
	tx, err := sender.active.db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	future := time.Now().Add(24 * time.Hour).UnixMilli()
	for _, completion := range []bool{false, true} {
		query := "SELECT id,record,pending,next FROM receipt_outbox"
		if completion {
			query = "SELECT id,record,pending,next FROM receipt_completions"
		}
		rows, err := tx.QueryContext(t.Context(), query)
		if err != nil {
			t.Fatal(err)
		}
		var values []receiptOutbox
		for rows.Next() {
			var id, record string
			var pending int
			var next int64
			if err := rows.Scan(&id, &record, &pending, &next); err != nil {
				t.Fatal(err)
			}
			value, err := sender.decryptControlOutbox(t.Context(), id, record, pending, next, completion)
			if err != nil {
				t.Fatal(err)
			}
			for index := range value.Returns {
				if value.Returns[index].Pending {
					value.Returns[index].Next = future
				}
			}
			values = append(values, value)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if err := rows.Close(); err != nil {
			t.Fatal(err)
		}
		for _, value := range values {
			if err := sender.writeControlOutbox(t.Context(), tx, value, completion); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	before := offlineQueueState(t, sender)
	all := offlinePackets(t, sender, 3*MaxQueued)
	for _, packet := range all {
		if bytes.Contains(packet, []byte(privateBody)) {
			t.Fatal("local decrypted body escaped into export")
		}
	}
	if !reflect.DeepEqual(all, offlinePackets(t, sender, 3*MaxQueued)) || before != offlineQueueState(t, sender) {
		t.Fatal("snapshot changed ciphertext, status, retry timing or return ownership")
	}
	all[0][0] ^= 1
	if reflect.DeepEqual(all, offlinePackets(t, sender, 3*MaxQueued)) {
		t.Fatal("caller mutation reached the owned store")
	}
	// Completing the first exchange retires the receiver's receipt returns. They
	// disappear from subsequent snapshots; received chat/history is not exported.
	for _, packet := range completions {
		if _, err := receiver.ReceiveVia(t.Context(), PathInternet, packet); err != nil {
			t.Fatal(err)
		}
	}
	offlinePackets(t, receiver, MaxQueued)
	stopSender()
	start(t, sender)
	if before != offlineQueueState(t, sender) {
		t.Fatal("restart changed queue ownership")
	}
	offlinePackets(t, sender, 3*MaxQueued)
	// Deliberately bypass Send's already-tested admission to model persisted
	// over-capacity data. Even a genuine additional signed envelope must fail
	// closed instead of yielding a truncated but successful export.
	packet := prepare(t, a, b, "over-capacity original")
	var wrap nostr.Event
	if err := json.Unmarshal(packet, &wrap); err != nil {
		t.Fatal(err)
	}
	rumor, err := receiver.unwrap(t.Context(), wrap)
	if err != nil {
		t.Fatal(err)
	}
	m := Message{ID: rumor.ID.Hex(), From: a.NostrPublicKey().Hex(), To: b.NostrPublicKey().Hex(), Body: rumor.Content, CreatedAt: int64(rumor.CreatedAt), Status: "queued"}
	record, err := sender.encrypt(t.Context(), m)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sender.active.db.ExecContext(t.Context(), "INSERT INTO messages(id,peer,created,status,record,wrapped,outgoing) VALUES(?,?,?,?,?,?,1)", m.ID, m.To, m.CreatedAt, m.Status, record, packet); err != nil {
		t.Fatal(err)
	}
	if packets, err := sender.OfflineEvents(t.Context()); !errors.Is(err, ErrStore) || packets != nil {
		t.Fatal("over-capacity queue returned a successful prefix", len(packets), err)
	}
	if _, err := sender.active.db.ExecContext(t.Context(), "DELETE FROM messages WHERE id=?", m.ID); err != nil {
		t.Fatal(err)
	}
}

func TestOfflineEventsAuthenticatesBothReturnQueuesAgainstTheirMessages(t *testing.T) {
	a, b, other := newIdentity(t), newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "a.db")})
	r := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	start(t, s)
	start(t, r)
	if _, err := s.Send(t.Context(), b.NostrPublicKey().Hex(), "delivered original"); err != nil {
		t.Fatal(err)
	}
	packet := offlinePackets(t, s, 1)[0]
	receipt, err := r.ReceiveVia(t.Context(), PathInternet, packet)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReceiveVia(t.Context(), PathInternet, receipt); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReceiveVia(t.Context(), PathBeacon, prepare(t, b, a, "incoming original")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Send(t.Context(), b.NostrPublicKey().Hex(), "queued prefix"); err != nil {
		t.Fatal(err)
	}
	before := offlinePackets(t, s, 3)
	for _, completion := range []bool{false, true} {
		query := "SELECT id,record FROM receipt_outbox LIMIT 1"
		corrupt := "UPDATE receipt_outbox SET record='invalid' WHERE id=?"
		restore := "UPDATE receipt_outbox SET record=? WHERE id=?"
		if completion {
			query = "SELECT id,record FROM receipt_completions LIMIT 1"
			corrupt = "UPDATE receipt_completions SET record='invalid' WHERE id=?"
			restore = "UPDATE receipt_completions SET record=? WHERE id=?"
		}
		var id, original string
		if err := s.active.db.QueryRowContext(t.Context(), query).Scan(&id, &original); err != nil {
			t.Fatal(err)
		}
		if _, err := s.active.db.ExecContext(t.Context(), corrupt, id); err != nil {
			t.Fatal(err)
		}
		if packets, err := s.OfflineEvents(t.Context()); !errors.Is(err, ErrStore) || packets != nil {
			t.Fatal("corrupt return allowed an original/other-control prefix", completion, len(packets), err)
		}
		if _, err := s.active.db.ExecContext(t.Context(), restore, original, id); err != nil {
			t.Fatal(err)
		}
		// Valid local ciphertext plus a valid outer packet is still insufficient
		// when the canonical message does not bind the claimed return recipient.
		var messageRecord string
		if err := s.active.db.QueryRowContext(t.Context(), "SELECT record FROM messages WHERE id=?", id).Scan(&messageRecord); err != nil {
			t.Fatal(err)
		}
		m, err := s.decrypt(t.Context(), id, messageRecord)
		if err != nil {
			t.Fatal(err)
		}
		m.From = other.NostrPublicKey().Hex()
		changed, err := s.encrypt(t.Context(), m)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.active.db.ExecContext(t.Context(), "UPDATE messages SET record=? WHERE id=?", changed, id); err != nil {
			t.Fatal(err)
		}
		if packets, err := s.OfflineEvents(t.Context()); !errors.Is(err, ErrStore) || packets != nil {
			t.Fatal("return lost canonical-message binding", completion, len(packets), err)
		}
		if _, err := s.active.db.ExecContext(t.Context(), "UPDATE messages SET record=? WHERE id=?", messageRecord, id); err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(before, offlinePackets(t, s, 3)) {
		t.Fatal("rejected snapshots changed authentic state")
	}
}

func offlineQueueState(t *testing.T, s *Service) string {
	t.Helper()
	var result strings.Builder
	// All three projections are ordered; encrypted records cover private state.
	rows, err := s.active.db.QueryContext(t.Context(), `SELECT 'message',id,record,status,next FROM messages
		UNION ALL SELECT 'receipt',id,record,CAST(pending AS TEXT),next FROM receipt_outbox
		UNION ALL SELECT 'completion',id,record,CAST(pending AS TEXT),next FROM receipt_completions ORDER BY 1,2`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var kind, id, record, status string
		var next int64
		if err := rows.Scan(&kind, &id, &record, &status, &next); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&result, "%s %s %s %s %d\n", kind, id, record, status, next)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return result.String()
}

func TestOfflineEventsFailureReturnsNoPrefixAndReleasesInvocation(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "queue.db")})
	if packets, err := s.OfflineEvents(t.Context()); !errors.Is(err, ErrUnavailable) || packets != nil {
		t.Fatal("unstarted owner exported data", len(packets), err)
	}
	stop := start(t, s)
	for index := range 2 {
		if _, err := s.Send(t.Context(), b.NostrPublicKey().Hex(), fmt.Sprintf("queued %d", index)); err != nil {
			t.Fatal(err)
		}
	}
	before := offlinePackets(t, s, 2)
	var last string
	var original []byte
	if err := s.active.db.QueryRowContext(t.Context(), "SELECT id,wrapped FROM messages ORDER BY id DESC LIMIT 1").Scan(&last, &original); err != nil {
		t.Fatal(err)
	}
	var badSignature nostr.Event
	if err := json.Unmarshal(original, &badSignature); err != nil {
		t.Fatal(err)
	}
	badSignature.Sig[0] ^= 1
	badSignedPacket, err := json.Marshal(badSignature)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{[]byte("not an encrypted event"), badSignedPacket, prepare(t, a, newIdentity(t), "wrong recipient")} {
		if _, err := s.active.db.ExecContext(t.Context(), "UPDATE messages SET wrapped=? WHERE id=?", bad, last); err != nil {
			t.Fatal(err)
		}
		if packets, err := s.OfflineEvents(t.Context()); !errors.Is(err, ErrStore) || packets != nil {
			t.Fatal("late corrupt row returned a prefix", len(packets), err)
		}
	}
	if _, err := s.active.db.ExecContext(t.Context(), "UPDATE messages SET wrapped=? WHERE id=?", original, last); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if packets, err := s.OfflineEvents(ctx); !errors.Is(err, context.Canceled) || packets != nil {
		t.Fatal("pre-cancelled snapshot returned data", len(packets), err)
	}
	// Occupy the sole SQL connection so cancellation happens during admitted
	// work, rather than before acquire. The method must retain no worker or slot.
	conn, err := s.active.db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	ctx, cancel = context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		packets, err := s.OfflineEvents(ctx)
		if packets != nil {
			done <- fmt.Errorf("cancelled snapshot returned %d packets", len(packets))
			return
		}
		done <- err
	}()
	eventually(t, func() bool { return len(s.active.slots) == 1 })
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("snapshot did not join cancellation")
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	if len(s.active.slots) != 0 || !reflect.DeepEqual(before, offlinePackets(t, s, 2)) {
		t.Fatal("cancelled operation leaked ownership or poisoned the next snapshot")
	}
	stop()
	if packets, err := s.OfflineEvents(t.Context()); !errors.Is(err, ErrUnavailable) || packets != nil {
		t.Fatal("retired owner exported data", len(packets), err)
	}
}
