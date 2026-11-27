package events

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
)

func TestStartupControlBindingsRejectChangedAuthenticatedMessageAssociations(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "sender.db")})
	r := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "recipient.db")})
	stop := start(t, s)
	start(t, r)
	m, err := s.Send(t.Context(), b.NostrPublicKey().Hex(), "retain every startup control association")
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := r.ReceiveVia(t.Context(), PathBeacon, offlinePackets(t, s, 1)[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReceiveVia(t.Context(), PathBeacon, receipt); err != nil {
		t.Fatal(err)
	}
	stop()
	db, err := sql.Open("sqlite", s.options.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var original string
	if err := db.QueryRowContext(t.Context(), "SELECT record FROM messages WHERE id=?", m.ID).Scan(&original); err != nil {
		t.Fatal(err)
	}
	for _, mutation := range []string{"author", "recipient", "receipt lane", "outgoing"} {
		t.Run(mutation, func(t *testing.T) {
			message, err := s.decrypt(t.Context(), m.ID, original)
			if err != nil {
				t.Fatal(err)
			}
			outgoing := 1
			switch mutation {
			case "author":
				message.From = b.NostrPublicKey().Hex()
			case "recipient":
				message.To = a.NostrPublicKey().Hex()
			case "receipt lane":
				message.Receipts[0].Kind = PathInternet
				message.FirstPath, message.Path = PathInternet, "internet"
			case "outgoing":
				outgoing = 0
			}
			changed, err := s.encrypt(t.Context(), message)
			if err != nil {
				t.Fatal(err)
			}
			// Each message record still authenticates. Startup must also enforce
			// its association with the separately authenticated terminal outbox.
			if _, err := s.decrypt(t.Context(), m.ID, changed); err != nil {
				t.Fatal("fixture did not retain a valid authenticated message", err)
			}
			if _, err := db.ExecContext(t.Context(), "UPDATE messages SET record=?,outgoing=? WHERE id=?", changed, outgoing, m.ID); err != nil {
				t.Fatal(err)
			}
			if err := s.initialize(t.Context(), db); !errors.Is(err, ErrStore) {
				t.Fatal("startup accepted changed terminal association", mutation, err)
			}
			if _, err := db.ExecContext(t.Context(), "UPDATE messages SET record=?,outgoing=1 WHERE id=?", original, m.ID); err != nil {
				t.Fatal(err)
			}
			if err := s.initialize(t.Context(), db); err != nil {
				t.Fatal("refusal poisoned the next authenticated startup", err)
			}
		})
	}
}
