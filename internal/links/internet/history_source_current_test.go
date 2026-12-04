package internet_test

import (
	"context"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestEventsWSSCompletedHistoryLosesProofWhenSignedSourceIsDisabledSmoke(t *testing.T) {
	id := fixtureIdentity(t)
	hub := &historyFixture{stored: make(map[nostr.ID]nostr.Event)}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hub.serve(t, w, r) }))
	defer server.Close()
	store := events.NewService(events.Options{Identity: id, DatabasePath: filepath.Join(t.TempDir(), "messages.db")})
	runHistoryStore(t, store)
	book, route := internet.ApprovedFixtureRoute(t, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	capacity := policy.NewConnectionBudget()
	client := events.NewInternetClient(events.InternetClientOptions{Identity: id, History: store, Transport: internet.NewFixtureTransport(book, capacity, policy.NewTrafficBudget(), roots, func() bool { return true }), KeepaliveAllowed: func() bool { return false }})
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- client.Run(ctx, route) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	for !client.Reconciled() {
		select {
		case <-ctx.Done():
			t.Fatal("actual retained set did not complete")
		case <-time.After(time.Millisecond):
		}
	}
	if _, err := book.SetSeedEnabled(ctx, route.ListKey, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	// The persisted approval change is authoritative immediately, independently
	// of when the reader goroutine observes cancellation and clears active state.
	if client.Reconciled() {
		t.Fatal("revoked source retained complete-history proof")
	}
}
