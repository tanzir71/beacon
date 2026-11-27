package internet_test

import (
	"context"
	"crypto/x509"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestOwnedInternetRuntimePacesAcceptedOriginalsWithoutClaimingDelivery(t *testing.T) {
	hub := &historyFixture{stored: make(map[nostr.ID]nostr.Event)}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hub.serve(t, w, r) }))
	t.Cleanup(server.Close)
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	book, _ := internet.ApprovedFixtureRoute(t, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
	id, recipient := fixtureIdentity(t), fixtureIdentity(t)
	store := events.NewService(events.Options{Identity: id, DatabasePath: filepath.Join(t.TempDir(), "events.db"), Internet: &events.InternetOptions{Sources: book, Transport: internet.NewFixtureTransport(book, policy.NewConnectionBudget(), policy.NewTrafficBudget(), roots, func() bool { return true }), KeepaliveAllowed: func() bool { return false }}})
	runHistoryStore(t, store)
	waitInternetRuntime(t, store, func(s events.InternetStatus) bool { return s.Ready == 1 && s.Reconciled == 1 })
	message, err := store.Send(t.Context(), recipient.NostrPublicKey().Hex(), "queued until an authenticated device receipt")
	if err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(9 * time.Second)
	for time.Now().Before(until) {
		time.Sleep(10 * time.Millisecond)
	}
	hub.mu.Lock()
	published := hub.publications
	hub.mu.Unlock()
	queued, err := store.Messages(t.Context(), recipient.NostrPublicKey().Hex())
	if err != nil || len(queued) != 1 || queued[0].ID != message.ID || queued[0].Status != "queued" || len(queued[0].Receipts) != 0 || len(queued[0].Paths) != 1 || queued[0].Paths[0].Offers < 2 || published != 1 {
		t.Fatal("logical retries repeated accepted originals or fabricated delivery", published, queued, err)
	}
}

func TestFourSourcesAndCompetingPeersProgressThroughSharedTrafficWindows(t *testing.T) {
	window := time.Duration(policy.Internet().TrafficWindowSeconds) * time.Second
	ctx, cancel := context.WithTimeout(t.Context(), 3*window+10*time.Second)
	defer cancel()
	roots := x509.NewCertPool()
	var endpoints []string
	var hubs []*historyFixture
	for range 4 {
		hub := &historyFixture{stored: make(map[nostr.ID]nostr.Event), forwardLive: true, lifetime: 3*window + 30*time.Second}
		hubs = append(hubs, hub)
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hub.serve(t, w, r) }))
		t.Cleanup(server.Close)
		roots.AddCert(server.Certificate())
		endpoints = append(endpoints, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
	}
	var budgets []*policy.TrafficBudget
	var capacities []*policy.ConnectionBudget
	create := func(id *identity.Identity, urls ...string) *events.Service {
		book, _ := internet.ApprovedFixtureRoutes(t, urls...)
		traffic, capacity := policy.NewTrafficBudget(), policy.NewConnectionBudget()
		budgets, capacities = append(budgets, traffic), append(capacities, capacity)
		return events.NewService(events.Options{Identity: id, DatabasePath: filepath.Join(t.TempDir(), "events.db"), Internet: &events.InternetOptions{
			Sources: book, Transport: internet.NewFixtureTransport(book, capacity, traffic, roots, func() bool { return true }), KeepaliveAllowed: func() bool { return false },
		}})
	}
	recipient := fixtureIdentity(t)
	type peer struct {
		id       *identity.Identity
		store    *events.Service
		stop     func()
		messages []events.Message
	}
	var peers []peer
	for index, endpoint := range endpoints {
		id := fixtureIdentity(t)
		sender := create(id, endpoint)
		p := peer{id: id, store: sender, stop: runHistoryStore(t, sender)}
		waitInternetRuntime(t, sender, func(s events.InternetStatus) bool { return s.Ready == 1 && s.Reconciled == 1 })
		for message := range 2 {
			queued, err := sender.Send(ctx, recipient.NostrPublicKey().Hex(), strings.Repeat("peer backlog ", 80)+fmt.Sprintf("%d/%d", index, message))
			if err != nil {
				t.Fatal(err)
			}
			p.messages = append(p.messages, queued)
		}
		peers = append(peers, p)
	}
	// One installation recovers distinct conversations from all four sources.
	// The four peers have independent approvals, stores and one source each.
	receiver := create(recipient, endpoints...)
	started := time.Now()
	stopReceiver := runHistoryStore(t, receiver)
	readyBy := time.Now().Add(6 * time.Second)
	for receiver.InternetStatus().Ready != 4 {
		if time.Now().After(readyBy) {
			t.Fatal("four sources did not become ready inside the existing six-second bound", receiver.InternetStatus(), budgets[len(budgets)-1].Snapshot(), capacities[len(capacities)-1].Snapshot())
		}
		time.Sleep(time.Millisecond)
	}
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	peakWaiting := 0
	nextReport := time.Now().Add(30 * time.Second)
	for {
		if status := receiver.InternetStatus(); status.Ready != 4 || status.Active != 4 {
			t.Fatal("healthy four-source cohort disconnected under local byte pressure", status)
		}
		for index, budget := range budgets {
			snapshot := budget.Snapshot()
			if snapshot.PendingBytes < 0 || snapshot.PayloadBytes < 0 || snapshot.PendingBytes+snapshot.PayloadBytes > snapshot.LimitBytes || snapshot.WaitingExchanges > 4 || snapshot.StartingConnections > 4 {
				t.Fatal("competing peers escaped shared byte/queue accounting", snapshot)
			}
			if index == len(budgets)-1 {
				peakWaiting = max(peakWaiting, snapshot.WaitingExchanges)
			}
		}
		for _, capacity := range capacities {
			if snapshot := capacity.Snapshot(); snapshot.Total > 32 || snapshot.Internet > 4 {
				t.Fatal("competing peers escaped socket ceilings", snapshot)
			}
		}
		delivered := 0
		for _, p := range peers {
			outgoing, err := p.store.Messages(ctx, recipient.NostrPublicKey().Hex())
			if err != nil {
				t.Fatal(err)
			}
			incoming, err := receiver.Messages(ctx, p.id.NostrPublicKey().Hex())
			if err != nil {
				t.Fatal(err)
			}
			if len(outgoing) != 2 || len(incoming) > 2 {
				t.Fatal("competing conversation lost or duplicated messages", len(outgoing), len(incoming))
			}
			for _, expected := range p.messages {
				for _, message := range outgoing {
					if message.ID == expected.ID && message.Status == "delivered" {
						if message.FirstPath != events.PathInternet || len(message.Receipts) != 1 || message.Body != expected.Body {
							t.Fatal("competing delivery lost authenticated evidence", message)
						}
						for _, received := range incoming {
							if received.ID == message.ID && received.Body == message.Body {
								delivered++
							}
						}
					}
				}
			}
		}
		returns, err := receiver.PendingReceipts(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if delivered == 8 && len(returns) == 0 {
			break
		}
		if time.Now().After(nextReport) {
			t.Logf("elapsed=%s delivered=%d returns=%d receiver=%+v traffic=%+v", time.Since(started).Round(time.Second), delivered, len(returns), receiver.InternetStatus(), budgets[len(budgets)-1].Snapshot())
			for index, p := range peers {
				t.Logf("peer=%d status=%+v traffic=%+v", index, p.store.InternetStatus(), budgets[index].Snapshot())
			}
			for index, hub := range hubs {
				hub.mu.Lock()
				t.Logf("source=%d publications=%d retained=%d fetched=%d", index, hub.publications, len(hub.stored), len(hub.fetched))
				hub.mu.Unlock()
			}
			nextReport = time.Now().Add(30 * time.Second)
		}
		select {
		case <-ctx.Done():
			t.Fatal("four-source conversations/receipts failed to progress in three unchanged traffic windows", delivered, len(returns), receiver.InternetStatus())
		case <-tick.C:
		}
	}
	if elapsed := time.Since(started); elapsed < window || peakWaiting < 2 {
		t.Fatal("fixture did not exercise shared-window contention", elapsed, peakWaiting)
	}
	for _, endpoint := range endpoints {
		items, err := receiver.InternetInventory(ctx, endpoint)
		if err != nil || len(items) != 4 {
			t.Fatal("a competing source lost original/terminal consumption", endpoint, len(items), err)
		}
	}
	stopReceiver()
	for _, p := range peers {
		p.stop()
	}
	for _, budget := range budgets {
		if snapshot := budget.Snapshot(); snapshot.PendingBytes != 0 || snapshot.WaitingExchanges != 0 || snapshot.StartingConnections != 0 {
			t.Fatal("stopped fairness owners retained credit or queue positions", snapshot)
		}
	}
	for _, capacity := range capacities {
		if capacity.Snapshot().Total != 0 {
			t.Fatal("stopped fairness owner retained sockets")
		}
	}
	t.Logf("four approved sources/eight messages from four peers consumed originals, receipts and terminals in %s; peak funding waiters %d", time.Since(started), peakWaiting)
}
