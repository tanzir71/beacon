package internet_test

import (
	"context"
	"crypto/x509"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip17"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestEventsWSSFullReceiptQueueStillRecoversLaterTerminalAndPostponedMessage(t *testing.T) {
	testEventsWSSFullReceiptQueue(t, false)
}

func TestEventsWSSCommittedCapacityReleaseWakesDeferredRecoveryWithKeepaliveSuppressed(t *testing.T) {
	testEventsWSSFullReceiptQueue(t, true)
}

func testEventsWSSFullReceiptQueue(t *testing.T, localRelease bool) {
	t.Helper()
	a, b := fixtureIdentity(t), fixtureIdentity(t)
	sender := events.NewService(events.Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "a.db")})
	runHistoryStore(t, sender)
	receiver := events.NewService(events.Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	runHistoryStore(t, receiver)
	if _, err := sender.Send(t.Context(), b.NostrPublicKey().Hex(), "free an authenticated return"); err != nil {
		t.Fatal(err)
	}
	packets, err := sender.WrappedEvents(t.Context())
	if err != nil || len(packets) != 1 {
		t.Fatal(err)
	}
	receipt, err := receiver.ReceiveVia(t.Context(), events.PathInternet, packets[0])
	if err != nil {
		t.Fatal(err)
	}
	terminalPacket, err := sender.ReceiveVia(t.Context(), events.PathInternet, receipt)
	if err != nil {
		t.Fatal(err)
	}
	var terminal nostr.Event
	if terminal.UnmarshalJSON(terminalPacket) != nil {
		t.Fatal("invalid terminal fixture")
	}
	for index := 1; index < events.MaxQueued; index++ {
		_, event, err := nip17.PrepareMessage(t.Context(), "occupy return "+strconv.Itoa(index), nil, a.Signer(), b.NostrPublicKey(), nil)
		if err != nil {
			t.Fatal(err)
		}
		packet, _ := event.MarshalJSON()
		if _, err := receiver.ReceiveVia(t.Context(), events.PathInternet, packet); err != nil {
			t.Fatal(err)
		}
	}
	_, later, err := nip17.PrepareMessage(t.Context(), "wait until a terminal frees capacity", nil, a.Signer(), b.NostrPublicKey(), nil)
	if err != nil {
		t.Fatal(err)
	}
	hub := &historyFixture{stored: map[nostr.ID]nostr.Event{later.ID: later}, live: &later, closed: make(chan struct{}, 8)}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hub.serve(t, w, r) }))
	defer server.Close()
	book, route := internet.ApprovedFixtureRoute(t, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	capacity := policy.NewConnectionBudget()
	client := events.NewInternetClient(events.InternetClientOptions{Identity: b, History: receiver, Transport: internet.NewFixtureTransport(book, capacity, policy.NewTrafficBudget(), roots, func() bool { return true }), KeepaliveAllowed: func() bool { return false }})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- client.Run(ctx, route) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
		if capacity.Snapshot().Total != 0 {
			t.Error("pressure recovery leaked source socket")
		}
	}()
	select {
	case <-hub.closed:
	case err := <-done:
		done <- nil
		t.Fatal("queue pressure ended source before catalog recovery", err)
	case <-time.After(4 * time.Second):
		t.Fatal("full queue stranded initial discovery")
	}
	for range 3 {
		if err := client.Reconcile(t.Context()); err != nil && !errors.Is(err, events.ErrBusy) {
			t.Fatal("postponed recovery disconnected instead of yielding", err)
		}
	}
	if !client.Ready() || client.Reconciled() {
		t.Fatal("full queue fabricated completion or stopped the stream")
	}
	hub.mu.Lock()
	fetchedBefore := len(hub.fetched)
	if !localRelease {
		hub.stored[terminal.ID] = terminal
	}
	hub.mu.Unlock()
	if fetchedBefore != 0 {
		t.Fatal("unchanged full queue repeatedly downloaded the blocked body", fetchedBefore)
	}
	if localRelease {
		// This authenticated completion arrives through another path. It must
		// wake the connected deferred query without a ping or caller Reconcile.
		if _, err := receiver.ReceiveVia(t.Context(), events.PathInternet, terminalPacket); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(6 * time.Second)
	for !client.Reconciled() {
		if !localRelease {
			if err := client.Reconcile(t.Context()); err != nil && !errors.Is(err, events.ErrBusy) {
				t.Fatal(err)
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("later terminal did not free the blocked message")
		}
		time.Sleep(time.Millisecond)
	}
	items, err := receiver.InternetInventory(t.Context(), route.URL)
	want := 2
	if localRelease {
		want = 1
	}
	if err != nil || len(items) != want {
		t.Fatal("terminal and postponed body were not really consumed", items, err)
	}
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if localRelease {
		if len(hub.fetched) != 1 || hub.fetched[0] != later.ID {
			t.Fatal("committed release did not wake exact deferred body", hub.fetched)
		}
	} else if len(hub.fetched) != 2 || hub.fetched[0] != terminal.ID || hub.fetched[1] != later.ID {
		t.Fatal("recovery did not prioritize capacity-releasing proof", hub.fetched)
	}
}
