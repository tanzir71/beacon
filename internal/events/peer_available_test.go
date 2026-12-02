package events

import (
	"context"
	"database/sql"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestAuthenticatedPeerAvailabilityWakesQueuedDeliveryBeforePeriodicRetry(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	receiver := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "receiver.db")})
	start(t, receiver)
	hints := make(chan string, 1)
	var online atomic.Bool
	sender := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "sender.db"), PeerAvailable: hints,
		Deliver: func(ctx context.Context, _ string, packet []byte) error {
			if !online.Load() {
				return ErrNoPath
			}
			return receiver.Receive(ctx, a.NostrPublicKey().Hex(), packet)
		}})
	start(t, sender)
	if _, err := sender.Send(t.Context(), b.NostrPublicKey().Hex(), "A returning connection wakes the existing queue"); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool {
		values := messages(t, sender, b)
		return len(values) == 1 && len(values[0].Paths) == 1 && values[0].Paths[0].Status == "unavailable"
	})
	online.Store(true)
	hints <- b.NostrPublicKey().Hex()
	deadline := time.Now().Add(time.Second)
	for {
		values := messages(t, sender, b)
		if len(values) == 1 && values[0].Status == "delivered" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("new authenticated route waited for the four-second fallback", values)
		}
		time.Sleep(time.Millisecond)
	}
	if values := messages(t, receiver, a); len(values) != 1 {
		t.Fatal("availability changed message identity or duplicated delivery", values)
	}
	close(hints) // A closed notification source must not stop the Events owner.
	if _, err := sender.Send(t.Context(), b.NostrPublicKey().Hex(), "The message store keeps working after notifications end"); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool {
		values := messages(t, sender, b)
		return len(values) == 2 && values[0].Status == "delivered" && values[1].Status == "delivered"
	})
	if values := messages(t, receiver, a); len(values) != 2 {
		t.Fatal("closed notification source lost later delivery", values)
	}
}

func TestPeerAvailabilityPreservesOtherRecipientsAndFailureBackoff(t *testing.T) {
	a, b, c := newIdentity(t), newIdentity(t), newIdentity(t)
	path := filepath.Join(t.TempDir(), "sender.db")
	sender := NewService(Options{Identity: a, DatabasePath: path})
	stop := start(t, sender)
	first, err := sender.Send(t.Context(), b.NostrPublicKey().Hex(), "Unavailable recipient")
	if err != nil {
		t.Fatal(err)
	}
	second, err := sender.Send(t.Context(), c.NostrPublicKey().Hex(), "Other recipient")
	if err != nil {
		t.Fatal(err)
	}
	stop()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	after := time.Now().Add(time.Hour).UnixMilli()
	if _, err := db.ExecContext(t.Context(), "UPDATE messages SET next=?", after); err != nil {
		t.Fatal(err)
	}
	owner := &invocation{db: db}
	read := func(id string) int64 {
		t.Helper()
		var next int64
		if err := db.QueryRowContext(t.Context(), "SELECT next FROM messages WHERE id=?", id).Scan(&next); err != nil {
			t.Fatal(err)
		}
		return next
	}
	for _, invalid := range []string{"", "not a public key", b.NostrPublicKey().Hex() + "0"} {
		if err := owner.wakePeerDelivery(t.Context(), invalid); err != nil {
			t.Fatal(err)
		}
		if read(first.ID) != after || read(second.ID) != after {
			t.Fatal("invalid hint changed queued work")
		}
	}
	if err := owner.wakePeerDelivery(t.Context(), b.NostrPublicKey().Hex()); err != nil {
		t.Fatal(err)
	}
	if read(first.ID) > time.Now().UnixMilli() || read(second.ID) != after {
		t.Fatal("hint woke the wrong recipient or left unavailable work delayed")
	}
	if _, err := db.ExecContext(t.Context(), "UPDATE messages SET attempts=1,next=? WHERE id=?", after, first.ID); err != nil {
		t.Fatal(err)
	}
	if err := owner.wakePeerDelivery(t.Context(), b.NostrPublicKey().Hex()); err != nil {
		t.Fatal(err)
	}
	if read(first.ID) != after {
		t.Fatal("availability bypassed failure backoff")
	}
}
