package internet_test

import (
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/app/delivery"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestEventsRuntimeDeliversThroughOwnedClientsAndAuthenticatedReceiptOnly(t *testing.T) {
	hub := &historyFixture{stored: make(map[nostr.ID]nostr.Event), forwardLive: true}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hub.serve(t, w, r) }))
	t.Cleanup(server.Close)
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	a, b := fixtureIdentity(t), fixtureIdentity(t)
	var budgets []*policy.ConnectionBudget
	create := func(id *identity.Identity) *events.Service {
		// Each installation owns its own source approvals and durable retry ledger.
		book, _ := internet.ApprovedFixtureRoute(t, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
		capacity := policy.NewConnectionBudget()
		budgets = append(budgets, capacity)
		return events.NewService(events.Options{Identity: id, DatabasePath: filepath.Join(t.TempDir(), "messages.db"), Internet: &events.InternetOptions{Sources: book, Transport: internet.NewFixtureTransport(book, capacity, policy.NewTrafficBudget(), roots, func() bool { return true })}})
	}
	sender, receiver := create(a), create(b)
	stopSender := runHistoryStore(t, sender)
	waitInternetRuntime(t, sender, func(s events.InternetStatus) bool { return s.Ready == 1 && s.Reconciled == 1 })
	message, err := sender.Send(t.Context(), b.NostrPublicKey().Hex(), "owned app delivery")
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(6 * time.Second)
	for {
		hub.mu.Lock()
		accepted := hub.publications > 0
		hub.mu.Unlock()
		if accepted {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("owned lane did not publish")
		}
		time.Sleep(time.Millisecond)
	}
	queued, err := sender.Messages(t.Context(), b.NostrPublicKey().Hex())
	if err != nil || len(queued) != 1 || queued[0].Status != "queued" || len(queued[0].Receipts) != 0 {
		t.Fatal("public OK fabricated recipient delivery", queued, err)
	}
	stopReceiver := runHistoryStore(t, receiver)
	deadline = time.Now().Add(6 * time.Second)
	for {
		arrived, err := sender.Messages(t.Context(), b.NostrPublicKey().Hex())
		if err != nil {
			t.Fatal(err)
		}
		returns, err := receiver.PendingReceipts(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		hub.mu.Lock()
		packets := len(hub.stored)
		hub.mu.Unlock()
		if len(arrived) == 1 && arrived[0].Status == "delivered" && packets == 3 && len(returns) == 0 {
			if arrived[0].ID != message.ID || arrived[0].FirstPath != events.PathInternet || len(arrived[0].Receipts) != 1 {
				t.Fatal("owned Internet lane lost authenticated evidence", arrived)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("owned runtime failed message/receipt/terminal exchange", arrived, len(returns), packets)
		}
		time.Sleep(time.Millisecond)
	}
	chat, err := receiver.Messages(t.Context(), a.NostrPublicKey().Hex())
	if err != nil || len(chat) != 1 || chat[0].ID != message.ID {
		t.Fatal("control exchange altered chat", chat, err)
	}
	stopReceiver()
	stopSender()
	for _, capacity := range budgets {
		if capacity.Snapshot().Total != 0 {
			t.Fatal("runtime returned with an open socket")
		}
	}
}

func waitInternetRuntime(t *testing.T, store *events.Service, predicate func(events.InternetStatus) bool) {
	t.Helper()
	deadline := time.Now().Add(6 * time.Second)
	for !predicate(store.InternetStatus()) {
		if time.Now().After(deadline) {
			t.Fatal("owned source state did not settle", store.InternetStatus())
		}
		time.Sleep(time.Millisecond)
	}
}

func TestEventsRuntimeOwnsFourSourcesRevocationPolicyAndPersistentRetry(t *testing.T) {
	roots := x509.NewCertPool()
	endpoints := make([]string, 0, 5)
	var hits atomic.Int32
	for range 5 {
		hub := &historyFixture{stored: make(map[nostr.ID]nostr.Event)}
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1); hub.serve(t, w, r) }))
		t.Cleanup(server.Close)
		roots.AddCert(server.Certificate())
		endpoints = append(endpoints, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
	}
	book, routes := internet.ApprovedFixtureRoutes(t, endpoints...)
	capacity := policy.NewConnectionBudget()
	traffic := policy.NewTrafficBudget()
	var mode atomic.Pointer[delivery.Policy]
	initial := delivery.Policy{Mode: "automatic"}
	mode.Store(&initial)
	allowed := func() bool { return mode.Load().Allows("internet", false) }
	store := events.NewService(events.Options{Identity: fixtureIdentity(t), DatabasePath: filepath.Join(t.TempDir(), "events.db"), Policy: func() delivery.Policy { return *mode.Load() }, Internet: &events.InternetOptions{Sources: book, Transport: internet.NewFixtureTransport(book, capacity, traffic, roots, allowed)}})
	if hits.Load() != 0 || store.InternetStatus().Active != 0 {
		t.Fatal("constructor dialed")
	}
	stop := runHistoryStore(t, store)
	waitInternetRuntime(t, store, func(s events.InternetStatus) bool { return s.Ready == 4 && s.Reconciled == 4 })
	if hits.Load() != 4 || capacity.Snapshot().Internet != 4 || store.InternetStatus().Attempts != 4 {
		t.Fatal("source fanout exceeded the real shared cap", hits.Load(), capacity.Snapshot(), store.InternetStatus())
	}
	due := make(map[string]time.Time)
	for _, route := range routes {
		next, err := book.InternetRetryAt(t.Context(), route, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		due[route.URL] = next
	}
	if _, err := book.SetSeedEnabled(t.Context(), routes[0].ListKey, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	store.RefreshInternet()
	waitInternetRuntime(t, store, func(s events.InternetStatus) bool { return s.Active == 0 })
	if capacity.Snapshot().Total != 0 || !store.Ready() {
		t.Fatal("source revocation leaked I/O or stopped messaging")
	}
	if _, err := book.SetSeedEnabled(t.Context(), routes[0].ListKey, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	store.RefreshInternet()
	waitInternetRuntime(t, store, func(s events.InternetStatus) bool { return s.Ready == 1 && s.Reconciled == 1 })
	if hits.Load() != 5 || store.InternetStatus().Attempts != 5 {
		t.Fatal("reenabling reset durable source retry", hits.Load(), store.InternetStatus())
	}
	routes, err := book.InternetSeedRoutes(t.Context(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range routes {
		next, err := book.InternetRetryAt(t.Context(), route, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if !due[route.URL].IsZero() && !next.Equal(due[route.URL]) {
			t.Fatal("source edit changed existing due time")
		}
	}
	for _, blocked := range []delivery.Policy{{Mode: "beacon"}, {Mode: "automatic", MailboxOnly: true}, {Mode: "beacon", Cautious: true, MailboxOnly: true}} {
		mode.Store(&blocked)
		store.RefreshInternet()
		waitInternetRuntime(t, store, func(s events.InternetStatus) bool { return s.Active == 0 })
		if capacity.Snapshot().Total != 0 || !store.Ready() {
			t.Fatal("policy shutdown did not join owned sockets")
		}
	}
	stop()
	mode.Store(&initial)
	stopAgain := runHistoryStore(t, store)
	// No due time has arrived; restarting Events must not recreate dial permits.
	until := time.Now().Add(1100 * time.Millisecond)
	for time.Now().Before(until) {
		if store.InternetStatus().Attempts != 5 || hits.Load() != 5 {
			t.Fatal("restart reset retry", store.InternetStatus())
		}
		time.Sleep(10 * time.Millisecond)
	}
	stopAgain()
	if capacity.Snapshot().Total != 0 {
		t.Fatal("Events returned before physical socket cleanup")
	}
}

func TestEventsRuntimeEmptyApprovedSetHasNoInternetAttemptsForSixtySeconds(t *testing.T) {
	// Use the real signed-book and Events runtime owners with no introductions.
	id := fixtureIdentity(t)
	book, err := addressbook.Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = book.Close() })
	capacity := policy.NewConnectionBudget()
	traffic := policy.NewTrafficBudget()
	store := events.NewService(events.Options{Identity: id, DatabasePath: filepath.Join(t.TempDir(), "events.db"), Internet: &events.InternetOptions{Sources: book, Transport: internet.New(book, capacity, traffic, func() bool { return true })}})
	stop := runHistoryStore(t, store)
	deadline := time.NewTimer(60 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-t.Context().Done():
			t.Fatal(t.Context().Err())
		case <-deadline.C:
			stop()
			return
		case <-tick.C:
			state := store.InternetStatus()
			if !store.Ready() || state.Attempts != 0 || state.Active != 0 || state.Ready != 0 || capacity.Snapshot().Total != 0 {
				t.Fatal("empty source runtime attempted network work", state)
			}
			// The complete shared byte allowance must remain unused, not expire to zero.
			finish, ok := traffic.Reserve(policy.Internet().SocketBytesMinute)
			if !ok {
				t.Fatal("idle runtime consumed socket bytes")
			}
			finish(policy.Internet().SocketBytesMinute)
		}
	}
}
