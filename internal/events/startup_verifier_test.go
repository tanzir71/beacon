package events

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip17"
)

func TestStartupVerifierRejectsInvalidSignatureBeforeCommittingBackfill(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	database := filepath.Join(t.TempDir(), "startup.db")
	s := NewService(Options{Identity: b, DatabasePath: database})
	stop := start(t, s)
	_, event, err := nip17.PrepareMessage(t.Context(), "all startup signatures must finish", nil, a.Signer(), b.NostrPublicKey(), nil)
	if err != nil {
		t.Fatal(err)
	}
	packet, _ := event.MarshalJSON()
	if err := s.ReceiveWrapped(t.Context(), packet); err != nil {
		t.Fatal(err)
	}
	stop()
	db, err := sql.Open("sqlite", database)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	event.Sig[0] ^= 1
	packet, _ = event.MarshalJSON()
	if _, err := db.ExecContext(t.Context(), "UPDATE messages SET wrapped=?", packet); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), "DELETE FROM giftwraps"); err != nil {
		t.Fatal(err)
	}
	if err := s.initialize(t.Context(), db); !errors.Is(err, ErrStore) {
		t.Fatal("asynchronous signature did not prevent startup commit", err)
	}
	var count int
	if err := db.QueryRowContext(t.Context(), "SELECT count(*) FROM giftwraps").Scan(&count); err != nil || count != 0 {
		t.Fatal("invalid signature committed its tentative index backfill", count, err)
	}
}

func TestStartupVerifierCancellationJoinsWithoutGrantingReadiness(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	v := newStartupVerifier(ctx)
	cancel()
	if v.verify(nostr.Event{}) {
		t.Fatal("cancelled startup validation admitted work")
	}
	if err := v.finish(); err == nil {
		t.Fatal("cancelled startup validation succeeded")
	}
	v.close()
}
