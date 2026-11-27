package internet_test

import (
	"context"
	"crypto/x509"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/app/delivery"
	"github.com/tanzir71/beacon/internal/app/drill"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/links/reach"
)

func TestDrillClosesOwnedInternetClientsRefusesNewDialsAndExpiresWithoutResettingRetry(t *testing.T) {
	hub := &historyFixture{stored: make(map[nostr.ID]nostr.Event), forwardLive: true}
	var hits atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1); hub.serve(t, w, r) }))
	t.Cleanup(server.Close)
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	book, route := internet.ApprovedFixtureRoute(t, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
	capacity := policy.NewConnectionBudget()
	var controller *drill.Controller
	currentPolicy := func() delivery.Policy {
		return delivery.Policy{Mode: "automatic", InternetPaused: controller.InternetPaused()}
	}
	transport := internet.NewFixtureTransport(book, capacity, policy.NewTrafficBudget(), roots, func() bool { return currentPolicy().Allows("internet", false) })
	store := events.NewService(events.Options{Identity: fixtureIdentity(t), DatabasePath: filepath.Join(t.TempDir(), "messages.db"), Policy: currentPolicy, Internet: &events.InternetOptions{Sources: book, Transport: transport}})
	controller = drill.New(drill.Options{ActiveInternet: func() int { return store.InternetStatus().Active }, Refresh: store.RefreshInternet, Reach: func(ctx context.Context) (reach.Snapshot, error) {
		if err := ctx.Err(); err != nil {
			return reach.Snapshot{}, err
		}
		now := time.Now().Unix()
		return reach.Snapshot{State: reach.Unknown, ObservedAt: now, ValidUntil: now + 60, Evidence: []reach.Evidence{}}, nil
	}})
	controller.Start(t.Context())
	t.Cleanup(func() { _ = controller.Close() })
	stop := runHistoryStore(t, store)
	defer stop()
	waitInternetRuntime(t, store, func(state events.InternetStatus) bool { return state.Ready == 1 && state.Reconciled == 1 })
	initialHits, initialAttempts := hits.Load(), store.InternetStatus().Attempts
	retryBefore, err := book.InternetRetryAt(t.Context(), route, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := controller.Begin(t.Context(), drill.MinDurationSeconds); err != nil {
		t.Fatal(err)
	}
	read := func() drill.Status {
		t.Helper()
		value, err := controller.Snapshot(t.Context(), "en")
		if err != nil || value.Current == nil {
			t.Fatal("drill status unavailable", err)
		}
		return *value.Current
	}
	deadline := time.Now().Add(4 * time.Second)
	for read().State != "running" && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if status := read(); status.State != "running" || status.InternetBefore != 1 || !controller.InternetPaused() || store.InternetStatus().Active != 0 || capacity.Snapshot().Total != 0 || !store.Ready() {
		t.Fatal("drill claimed running before the actual Internet owners joined", status, store.InternetStatus(), capacity.Snapshot())
	}
	if client, err := transport.Client(t.Context(), route); !errors.Is(err, internet.ErrAdmission) || client != nil {
		if client != nil {
			_ = client.Close()
		}
		t.Fatal("paused policy admitted a new guarded client", err)
	}
	if hits.Load() != initialHits || store.InternetStatus().Attempts != initialAttempts {
		t.Fatal("the drill made a new Internet attempt", hits.Load(), store.InternetStatus())
	}
	retryPaused, err := book.InternetRetryAt(t.Context(), route, time.Now())
	if err != nil || !retryPaused.Equal(retryBefore) {
		t.Fatal("refused drill work spent or reset retry state", retryBefore, retryPaused, err)
	}
	deadline = time.Now().Add(7 * time.Second)
	for read().State != "completed" && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if status := read(); status.State != "completed" || controller.InternetPaused() || !currentPolicy().Allows("internet", false) || len(status.Answered) != 0 || status.After.Coverage.Internet {
		t.Fatal("expiry retained its restriction or fabricated reach evidence", status)
	}
	// A successful old connection does not authorize an early replacement. Let
	// the original durable due time arrive instead of resetting it for the test.
	deadline = time.Now().Add(6 * time.Second)
	if retryBefore.After(time.Now()) {
		deadline = retryBefore.Add(6 * time.Second)
	}
	for store.InternetStatus().Ready != 1 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if store.InternetStatus().Ready != 1 || hits.Load() <= initialHits {
		t.Fatal("normal budget-admitted Internet work did not resume after expiry", store.InternetStatus(), retryBefore, hits.Load())
	}
}
