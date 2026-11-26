package addressbook

import (
	"bytes"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestDialBackoffSurvivesRestartAndRecordRefresh(t *testing.T) {
	owner, remote := testIdentity(t), testIdentity(t)
	path := filepath.Join(t.TempDir(), "book.db")
	b, err := Open(t.Context(), path, owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	r := testRecord(remote, recordTime)
	r.ExpiresAt = r.IssuedAt + 86400
	wire := signedRecord(t, remote, r)
	if _, err := b.Import(t.Context(), wire, recordTime); err != nil {
		t.Fatal(err)
	}
	now := recordTime
	var old *DialReservation
	for i, seconds := range []int{30, 120, 600, 3600, 3600} {
		reservation, err := b.ReserveDial(t.Context(), wire, now)
		if err != nil || !reservation.Granted() {
			t.Fatal("due record was not reserved", i, err)
		}
		delay := reservation.NextAttempt().Sub(now)
		base := time.Duration(seconds) * time.Second
		if delay < base*8/10 || delay > base*12/10 {
			t.Fatal("retry outside specified jitter", i, delay)
		}
		if again, err := b.ReserveDial(t.Context(), wire, now); err != nil || again.Granted() {
			t.Fatal("duplicate reservation", err)
		}
		if err := b.Close(); err != nil {
			t.Fatal(err)
		}
		b, err = Open(t.Context(), path, owner)
		if err != nil {
			t.Fatal(err)
		}
		if again, err := b.ReserveDial(t.Context(), wire, reservation.NextAttempt().Add(-time.Millisecond)); err != nil || again.Granted() {
			t.Fatal("restart bypassed persisted backoff", err)
		}
		// A signed new port cannot purchase another attempt inside this step.
		r.IssuedAt = now.Add(time.Second).Unix()
		r.ExpiresAt = r.IssuedAt + 86400
		r.Addresses[0] = "/ip4/192.168.1.8/tcp/4002/p2p/" + r.PeerID
		wire = signedRecord(t, remote, r)
		if _, err := b.Import(t.Context(), wire, now.Add(time.Second)); err != nil {
			t.Fatal(err)
		}
		if again, err := b.ReserveDial(t.Context(), wire, now.Add(time.Second)); err != nil || again.Granted() {
			t.Fatal("record refresh erased backoff", err)
		}
		if old != nil {
			if err := b.DialSucceeded(t.Context(), old); err != nil {
				t.Fatal(err)
			}
		}
		old, now = reservation, reservation.NextAttempt()
	}
	// Only the current receipt can reset the step, without accelerating its due time.
	if err := b.DialSucceeded(t.Context(), old); err != nil {
		t.Fatal(err)
	}
	if again, err := b.ReserveDial(t.Context(), wire, now.Add(-time.Millisecond)); err != nil || again.Granted() {
		t.Fatal("success accelerated retry", err)
	}
	reservation, err := b.ReserveDial(t.Context(), wire, now)
	if err != nil || !reservation.Granted() {
		t.Fatal(err)
	}
	if delay := reservation.NextAttempt().Sub(now); delay < 24*time.Second || delay > 36*time.Second {
		t.Fatal("successful connection did not reset retry progression", delay)
	}
}

func TestDialReservationRequiresCurrentAuthenticRecordAndEncryptedBoundState(t *testing.T) {
	owner, remote := testIdentity(t), testIdentity(t)
	path := filepath.Join(t.TempDir(), "book.db")
	b, err := Open(t.Context(), path, owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	wire := signedRecord(t, remote, testRecord(remote, recordTime))
	if reservation, err := b.ReserveDial(t.Context(), wire, recordTime); err == nil || reservation != nil {
		t.Fatal("unstored record was reserved")
	}
	if _, err := b.Import(t.Context(), wire, recordTime); err != nil {
		t.Fatal(err)
	}
	bad := bytes.Clone(wire)
	bad[len(bad)/2] ^= 1
	if reservation, err := b.ReserveDial(t.Context(), bad, recordTime); err == nil || reservation != nil {
		t.Fatal("bad signature reserved")
	}
	if reservation, err := b.ReserveDial(t.Context(), wire, recordTime.Add(24*time.Hour)); !errors.Is(err, ErrExpired) || reservation != nil {
		t.Fatal("expired record reserved", err)
	}
	reservation, err := b.ReserveDial(t.Context(), wire, recordTime)
	if err != nil || !reservation.Granted() {
		t.Fatal(err)
	}
	var payload string
	if err := b.db.QueryRowContext(t.Context(), "SELECT payload FROM dial_state").Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains([]byte(payload), []byte(remote.NostrPublicKey().Hex())) || bytes.Contains([]byte(payload), []byte("next_attempt")) {
		t.Fatal("retry metadata stored as plaintext")
	}
	if _, err := b.db.ExecContext(t.Context(), "UPDATE dial_state SET payload=?", payload+"!"); err != nil {
		t.Fatal(err)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	if reopened, err := Open(t.Context(), path, owner); !errors.Is(err, ErrStore) {
		if reopened != nil {
			_ = reopened.Close()
		}
		t.Fatal("corrupt retry state accepted", err)
	}
}
