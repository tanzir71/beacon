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
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestControlReturnsPreferTheirAuthenticatedArrivalSource(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	roots := x509.NewCertPool()
	var endpoints []string
	var hubs []*historyFixture
	for range 2 {
		hub := &historyFixture{stored: make(map[nostr.ID]nostr.Event), forwardLive: true}
		hubs = append(hubs, hub)
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hub.serve(t, w, r) }))
		t.Cleanup(server.Close)
		roots.AddCert(server.Certificate())
		endpoints = append(endpoints, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
	}
	create := func(id *identity.Identity, urls ...string) *events.Service {
		book, _ := internet.ApprovedFixtureRoutes(t, urls...)
		return events.NewService(events.Options{Identity: id, DatabasePath: filepath.Join(t.TempDir(), "events.db"), Internet: &events.InternetOptions{
			Sources: book, Transport: internet.NewFixtureTransport(book, policy.NewConnectionBudget(), policy.NewTrafficBudget(), roots, func() bool { return true }), KeepaliveAllowed: func() bool { return false },
		}})
	}
	a, b := fixtureIdentity(t), fixtureIdentity(t)
	sender, receiver := create(a, endpoints[0]), create(b, endpoints...)
	runHistoryStore(t, sender)
	runHistoryStore(t, receiver)
	waitInternetRuntime(t, sender, func(s events.InternetStatus) bool { return s.Ready == 1 && s.Reconciled == 1 })
	waitInternetRuntime(t, receiver, func(s events.InternetStatus) bool { return s.Ready == 2 && s.Reconciled == 2 })
	message, err := sender.Send(ctx, b.NostrPublicKey().Hex(), "return through the source that carried this message")
	if err != nil {
		t.Fatal(err)
	}
	for {
		outgoing, err := sender.Messages(ctx, b.NostrPublicKey().Hex())
		if err != nil {
			t.Fatal(err)
		}
		returns, err := receiver.PendingReceipts(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(outgoing) == 1 && outgoing[0].ID == message.ID && outgoing[0].Status == "delivered" && len(returns) == 0 {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("actual original/receipt/terminal exchange did not complete", ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}
	hubs[1].mu.Lock()
	defer hubs[1].mu.Unlock()
	if hubs[1].publications != 0 || len(hubs[1].stored) != 0 {
		t.Fatal("a return consumed traffic at an unrelated source despite its authenticated live arrival route", hubs[1].publications, len(hubs[1].stored))
	}
}

func TestControlReturnFallsBackAfterItsObservedSourceStopsAnswering(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	a, b := fixtureIdentity(t), fixtureIdentity(t)
	// Two approved endpoints serve the same retained backend. The first keeps
	// its stream open but silently stops answering receipt publications.
	hub := &historyFixture{stored: make(map[nostr.ID]nostr.Event), forwardLive: true}
	roots := x509.NewCertPool()
	var endpoints []string
	for index := range 2 {
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if index == 0 {
				hub.serveDroppingRecipient(t, w, r, a.NostrPublicKey().Hex())
			} else {
				// The secondary must not create another arrival hint before
				// the first source fails. Retained history stays available.
				hub.serveWithRecipientFault(t, w, r, "", b.NostrPublicKey().Hex())
			}
		}))
		t.Cleanup(server.Close)
		roots.AddCert(server.Certificate())
		endpoints = append(endpoints, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
	}
	create := func(id *identity.Identity, urls ...string) *events.Service {
		book, _ := internet.ApprovedFixtureRoutes(t, urls...)
		return events.NewService(events.Options{Identity: id, DatabasePath: filepath.Join(t.TempDir(), "events.db"), Internet: &events.InternetOptions{
			Sources: book, Transport: internet.NewFixtureTransport(book, policy.NewConnectionBudget(), policy.NewTrafficBudget(), roots, func() bool { return true }), KeepaliveAllowed: func() bool { return false },
		}})
	}
	sender, receiver := create(a, endpoints[0]), create(b, endpoints...)
	runHistoryStore(t, sender)
	runHistoryStore(t, receiver)
	waitInternetRuntime(t, sender, func(s events.InternetStatus) bool { return s.Ready == 1 && s.Reconciled == 1 })
	waitInternetRuntime(t, receiver, func(s events.InternetStatus) bool { return s.Ready == 2 && s.Reconciled == 2 })
	started := time.Now()
	message, err := sender.Send(ctx, b.NostrPublicKey().Hex(), "fallback still needs a device receipt")
	if err != nil {
		t.Fatal(err)
	}
	for {
		outgoing, err := sender.Messages(ctx, b.NostrPublicKey().Hex())
		if err != nil {
			t.Fatal(err)
		}
		returns, err := receiver.PendingReceipts(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(outgoing) == 1 && outgoing[0].ID == message.ID && outgoing[0].Status == "delivered" && len(returns) == 0 {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("an unresponsive observed source prevented approved fallback", ctx.Err(), receiver.InternetStatus())
		case <-time.After(10 * time.Millisecond):
		}
	}
	if receiver.InternetStatus().Ready != 2 {
		t.Fatal("fallback replaced healthy connection ownership", receiver.InternetStatus())
	}
	if time.Since(started) < 2*time.Second {
		t.Fatal("the observed source never exercised its unchanged response deadline")
	}
}
