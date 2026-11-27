package events

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"fiatjaf.com/nostr/nip17"
	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func offlineReturnRouteOptions() *InternetOptions {
	return &InternetOptions{Sources: &emptyInternetSources{}, Transport: internet.New(nil, policy.NewConnectionBudget(), policy.NewTrafficBudget(), func() bool { return true })}
}

func TestReturnRouteUsesOnlyTheCurrentStoresAuthenticatedParent(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "routes.db"), Internet: offlineReturnRouteOptions()})
	stop := start(t, s)
	_, event, err := nip17.PrepareMessage(t.Context(), "committed return parent", nil, a.Signer(), b.NostrPublicKey(), nil)
	if err != nil {
		t.Fatal(err)
	}
	packet, _ := event.MarshalJSON()
	const endpoint = "wss://return.example/inbox/"
	if err := s.ReceiveInternet(t.Context(), endpoint, packet); err != nil {
		t.Fatal(err)
	}
	offers, err := s.PendingReceipts(t.Context())
	if err != nil || len(offers) != 1 {
		t.Fatal(offers, err)
	}
	offer := offers[0]
	if sources, err := s.internetReturnSources(t.Context(), offer.scope, offer); err != nil || len(sources) != 1 || sources[0] != endpoint {
		t.Fatal("committed parent lost its exact source", sources, err)
	}
	scope, ctx, release, err := s.acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var source, encrypted string
	if err := scope.db.QueryRowContext(ctx, "SELECT source,record FROM internet_seen WHERE id=?", event.ID.Hex()).Scan(&source, &encrypted); err != nil {
		release()
		t.Fatal(err)
	}
	release()
	var record internetSeenRecord
	if err := s.inventoryDecrypt(t.Context(), encrypted, &record); err != nil {
		t.Fatal(err)
	}
	setRecord := func(value internetSeenRecord) {
		t.Helper()
		wire, err := s.inventoryEncrypt(t.Context(), value)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := scope.db.ExecContext(t.Context(), "UPDATE internet_seen SET record=? WHERE id=? AND source=?", wire, event.ID.Hex(), source); err != nil {
			t.Fatal(err)
		}
	}
	legacy := record
	legacy.Class = 0
	setRecord(legacy)
	if sources, err := s.internetReturnSources(t.Context(), scope, offer); err != nil || len(sources) != 0 {
		t.Fatal("an older journal became invalid or invented a classified hint", sources, err)
	}
	wrong := record
	wrong.MessageID = event.ID.Hex()
	setRecord(wrong)
	if _, err := s.internetReturnSources(t.Context(), scope, offer); !errors.Is(err, ErrStore) {
		t.Fatal("another parent supplied a return route", err)
	}
	setRecord(record)
	stop()
	start(t, s)
	if _, err := s.internetReturnSources(t.Context(), scope, offer); err == nil {
		t.Fatal("a retired invocation queried replacement route state")
	}
	offers, err = s.PendingReceipts(t.Context())
	if err != nil || len(offers) != 1 {
		t.Fatal(offers, err)
	}
	if sources, err := s.internetReturnSources(t.Context(), offers[0].scope, offers[0]); err != nil || len(sources) != 1 || sources[0] != endpoint {
		t.Fatal("restart lost the authenticated routing hint", sources, err)
	}
}

func TestTerminalReturnRouteUsesTheCommittedReceiptParent(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "sender.db"), Internet: offlineReturnRouteOptions()})
	r := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "receiver.db")})
	start(t, s)
	start(t, r)
	if _, err := s.Send(t.Context(), b.NostrPublicKey().Hex(), "terminal has a receipt parent"); err != nil {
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
	const endpoint = "wss://terminal.example/inbox/"
	if err := s.ReceiveInternet(t.Context(), endpoint, receipt); err != nil {
		t.Fatal(err)
	}
	offers, err := s.PendingReceiptCompletions(t.Context())
	if err != nil || len(offers) != 1 {
		t.Fatal(offers, err)
	}
	var outer struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(receipt, &outer); err != nil || offers[0].parent != outer.ID {
		t.Fatal("terminal hint did not bind its exact consumed receipt", err)
	}
	if sources, err := s.internetReturnSources(t.Context(), offers[0].scope, offers[0]); err != nil || len(sources) != 1 || sources[0] != endpoint {
		t.Fatal("terminal route used something other than its receipt's source", sources, err)
	}
}
