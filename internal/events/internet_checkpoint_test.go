package events

import (
	"errors"
	"path/filepath"
	"testing"

	"fiatjaf.com/nostr"
)

func TestInternetCheckpointCommitWakesWaitersAndInvalidPacketsDoNot(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "events.db")})
	start(t, s)
	changes, err := s.recoveryChanges(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ReceiveInternet(t.Context(), "wss://checkpoint.example/", prepare(t, a, b, "committed source fact")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-changes:
	default:
		t.Fatal("committed exact source membership did not wake funding waiters")
	}
	changes, err = s.recoveryChanges(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ReceiveInternet(t.Context(), "wss://checkpoint.example/", []byte("invalid")); err == nil {
		t.Fatal("invalid checkpoint accepted")
	}
	select {
	case <-changes:
		t.Fatal("unverified packet signalled committed progress")
	default:
	}
}

func TestInternetCheckpointConsumptionIsExactAuthenticatedAndRunBound(t *testing.T) {
	f := newInternetCatalogFixture(t, 3, 1)
	first, _ := nostr.IDFromHex("0000000000000000000000000000000000000000000000000000000000000001")
	deferred, _ := nostr.IDFromHex("0000000000000000000000000000000000000000000000000000000000000003")
	if known, err := f.service.internetCheckpointConsumed(t.Context(), f.endpoint, first, f.scope); err != nil || !known {
		t.Fatal("authenticated exact membership lost", known, err)
	}
	if known, err := f.service.internetCheckpointConsumed(t.Context(), f.endpoint, deferred, f.scope); err != nil || known {
		t.Fatal("deferred work skipped", known, err)
	}
	if known, err := f.service.internetCheckpointConsumed(t.Context(), "wss://other.example/", first, f.scope); err != nil || known {
		t.Fatal("membership crossed sources", known, err)
	}
	var record string
	if err := f.scope.db.QueryRowContext(t.Context(), "SELECT record FROM internet_seen WHERE id=?", first.Hex()).Scan(&record); err != nil {
		t.Fatal(err)
	}
	if _, err := f.scope.db.ExecContext(t.Context(), "UPDATE internet_seen SET record='invalid' WHERE id=?", first.Hex()); err != nil {
		t.Fatal(err)
	}
	if known, err := f.service.internetCheckpointConsumed(t.Context(), f.endpoint, first, f.scope); !errors.Is(err, ErrStore) || known {
		t.Fatal("unauthenticated checkpoint skipped network verification", known, err)
	}
	if _, err := f.scope.db.ExecContext(t.Context(), "UPDATE internet_seen SET record=? WHERE id=?", record, first.Hex()); err != nil {
		t.Fatal(err)
	}
	f.stop()
	start(t, f.service)
	if known, err := f.service.internetCheckpointConsumed(t.Context(), f.endpoint, first, f.scope); !errors.Is(err, ErrUnavailable) || known {
		t.Fatal("checkpoint entered a replacement Run", known, err)
	}
}
