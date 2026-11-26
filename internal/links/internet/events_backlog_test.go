package internet_test

import (
	"context"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip17"
	"github.com/coder/websocket"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestEventsRuntimeBacklogAndReceiptWorkProgressAcrossRealTrafficWindows(t *testing.T) {
	// A real shared allowance, no private clock or rate override. One original,
	// recipient receipt and terminal per message must cross the guarded sockets.
	limit := time.Duration(policy.Internet().TrafficWindowSeconds) * time.Second
	ctx, cancel := context.WithTimeout(t.Context(), 3*limit+10*time.Second)
	defer cancel()
	hub := &historyFixture{stored: make(map[nostr.ID]nostr.Event), forwardLive: true, lifetime: 3*limit + 15*time.Second}
	a, b := fixtureIdentity(t), fixtureIdentity(t)
	var budgets []*policy.TrafficBudget
	var capacities []*policy.ConnectionBudget
	create := func(id *identity.Identity) *events.Service {
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hub.serve(t, w, r) }))
		t.Cleanup(server.Close)
		book, _ := internet.ApprovedFixtureRoute(t, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
		roots := x509.NewCertPool()
		roots.AddCert(server.Certificate())
		budget, capacity := policy.NewTrafficBudget(), policy.NewConnectionBudget()
		budgets, capacities = append(budgets, budget), append(capacities, capacity)
		return events.NewService(events.Options{Identity: id, DatabasePath: filepath.Join(t.TempDir(), "messages.db"), Internet: &events.InternetOptions{Sources: book, Transport: internet.NewFixtureTransport(book, capacity, budget, roots, func() bool { return true }), KeepaliveAllowed: func() bool { return false }}})
	}
	sender, receiver := create(a), create(b)
	stopSender, stopReceiver := runHistoryStore(t, sender), runHistoryStore(t, receiver)
	waitInternetRuntime(t, sender, func(s events.InternetStatus) bool { return s.Ready == 1 && s.Reconciled == 1 })
	waitInternetRuntime(t, receiver, func(s events.InternetStatus) bool { return s.Ready == 1 && s.Reconciled == 1 })
	started := time.Now()
	const count = 8
	ids := make(map[string]bool, count)
	for index := range count {
		message, err := sender.Send(ctx, b.NostrPublicKey().Hex(), strings.Repeat("backlog ", 125)+string(rune('A'+index)))
		if err != nil {
			t.Fatal(err)
		}
		ids[message.ID] = true
	}
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		for _, budget := range budgets {
			snapshot := budget.Snapshot()
			if snapshot.PendingBytes < 0 || snapshot.PayloadBytes < 0 || snapshot.PendingBytes+snapshot.PayloadBytes > snapshot.LimitBytes {
				t.Fatal("shared allowance exceeded under sustained work", snapshot)
			}
		}
		for _, capacity := range capacities {
			if counts := capacity.Snapshot(); counts.Total > 32 || counts.Internet > 4 {
				t.Fatal("backlog escaped physical socket limits", counts)
			}
		}
		messages, err := sender.Messages(ctx, b.NostrPublicKey().Hex())
		if err != nil {
			t.Fatal(err)
		}
		delivered := 0
		for _, message := range messages {
			if message.Status == "delivered" {
				if !ids[message.ID] || message.FirstPath != events.PathInternet || len(message.Receipts) != 1 {
					t.Fatal("backlog fabricated or lost recipient evidence", message)
				}
				delivered++
			}
		}
		returns, err := receiver.PendingReceipts(ctx)
		if err != nil {
			t.Fatal(err)
		}
		hub.mu.Lock()
		stored := len(hub.stored)
		hub.mu.Unlock()
		if delivered == count && len(returns) == 0 && stored == 3*count {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("data/receipt/terminal work failed to progress within three unchanged traffic windows", ctx.Err(), delivered, len(returns), stored, sender.InternetStatus(), receiver.InternetStatus())
		case <-tick.C:
		}
	}
	if time.Since(started) < limit {
		t.Fatal("fixture did not cross a real traffic window")
	}
	chat, err := receiver.Messages(ctx, a.NostrPublicKey().Hex())
	if err != nil || len(chat) != count {
		t.Fatal("backlog replay duplicated or lost chat", len(chat), err)
	}
	stopReceiver()
	stopSender()
	for _, budget := range budgets {
		if snapshot := budget.Snapshot(); snapshot.PendingBytes != 0 {
			t.Fatal("stopped runtime retained funded/pending bytes", snapshot)
		}
	}
	for _, capacity := range capacities {
		if capacity.Snapshot().Total != 0 {
			t.Fatal("stopped backlog runtime leaked sockets")
		}
	}
	t.Logf("eight authenticated exchanges completed across actual traffic windows in %s", time.Since(started))
}

func holdRemainingTraffic(t *testing.T, traffic *policy.TrafficBudget) func() {
	t.Helper()
	type held struct {
		finish func(int)
		size   int
	}
	var reservations []held
	for _, size := range []int{1024, 1} {
		for range policy.Internet().SocketBytesMinute/size + 1 {
			finish, ok := traffic.Reserve(size)
			if !ok {
				break
			}
			reservations = append(reservations, held{finish, size})
		}
	}
	if finish, ok := traffic.Reserve(1); ok {
		finish(1)
		t.Fatal("fixture did not hold all remaining shared bytes")
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			for _, r := range reservations {
				r.finish(r.size)
			}
		})
	}
}

func TestEventsWSSRecoveryWaitsForBytesBeforeItsResponseDeadlineStarts(t *testing.T) {
	a, b := fixtureIdentity(t), fixtureIdentity(t)
	_, event, err := nip17.PrepareMessage(t.Context(), "recover after local allowance returns", nil, a.Signer(), b.NostrPublicKey(), nil)
	if err != nil {
		t.Fatal(err)
	}
	hub := &historyFixture{stored: make(map[nostr.ID]nostr.Event)}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hub.serve(t, w, r) }))
	t.Cleanup(server.Close)
	book, route := internet.ApprovedFixtureRoute(t, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	traffic, capacity := policy.NewTrafficBudget(), policy.NewConnectionBudget()
	store := events.NewService(events.Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "messages.db")})
	runHistoryStore(t, store)
	client := events.NewInternetClient(events.InternetClientOptions{Identity: b, History: store, Transport: internet.NewFixtureTransport(book, capacity, traffic, roots, func() bool { return true }), KeepaliveAllowed: func() bool { return false }})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- client.Run(ctx, route) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
		if capacity.Snapshot().Total != 0 {
			t.Error("recovery owner leaked socket")
		}
	})
	deadline := time.Now().Add(4 * time.Second)
	for !client.Reconciled() {
		if time.Now().After(deadline) {
			t.Fatal("initial retained snapshot did not complete")
		}
		time.Sleep(time.Millisecond)
	}
	release := holdRemainingTraffic(t, traffic)
	defer release()
	hub.mu.Lock()
	hub.stored[event.ID] = event
	hub.mu.Unlock()
	recovered := make(chan error, 1)
	go func() { recovered <- client.Reconcile(t.Context()) }()
	select {
	case err := <-recovered:
		t.Fatal("local allowance wait exhausted a response deadline before sending", err)
	case <-time.After(3 * time.Second):
	}
	// This read must not queue behind any store lease held across the byte wait.
	readCtx, stopRead := context.WithTimeout(t.Context(), 500*time.Millisecond)
	items, err := store.Messages(readCtx, a.NostrPublicKey().Hex())
	stopRead()
	if err != nil || len(items) != 0 || !client.Ready() || traffic.Snapshot().WaitingExchanges != 1 {
		t.Fatal("byte admission blocked local message operations", items, err)
	}
	release()
	select {
	case err := <-recovered:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("funded recovery failed to resume")
	}
	items, err = store.Messages(t.Context(), a.NostrPublicKey().Hex())
	if err != nil || len(items) != 1 || !client.Reconciled() {
		t.Fatal("resumed recovery lost authenticated message", items, err)
	}
}

func TestEventsWSSByteAdmissionTimeoutKeepsHealthyStreamForLaterPublication(t *testing.T) {
	from, to := fixtureIdentity(t), fixtureIdentity(t)
	_, event, err := nip17.PrepareMessage(t.Context(), "publish after allowance returns", nil, from.Signer(), to.NostrPublicKey(), nil)
	if err != nil {
		t.Fatal(err)
	}
	packet, err := event.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var publications atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.CloseNow() }()
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		for {
			_, wire, err := conn.Read(ctx)
			if err != nil {
				return
			}
			envelope, err := nostr.ParseMessage(string(wire))
			if err != nil {
				t.Error(err)
				return
			}
			if message, ok := envelope.(*nostr.EventEnvelope); ok {
				publications.Add(1)
				response, _ := (&nostr.OKEnvelope{EventID: message.ID, OK: true}).MarshalJSON()
				if conn.Write(ctx, websocket.MessageText, response) != nil {
					return
				}
			}
		}
	}))
	t.Cleanup(server.Close)
	book, route := internet.ApprovedFixtureRoute(t, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	capacity, traffic := policy.NewConnectionBudget(), policy.NewTrafficBudget()
	client := events.NewInternetClient(events.InternetClientOptions{Identity: from, Transport: internet.NewFixtureTransport(book, capacity, traffic, roots, func() bool { return true }), KeepaliveAllowed: func() bool { return false }, Receive: func(context.Context, []byte) error { return nil }})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- client.Run(ctx, route) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
		if capacity.Snapshot().Total != 0 {
			t.Error("publication owner leaked its socket")
		}
	})
	deadline := time.Now().Add(2 * time.Second)
	for !client.Ready() {
		if time.Now().After(deadline) {
			t.Fatal("source not ready")
		}
		time.Sleep(time.Millisecond)
	}
	release := holdRemainingTraffic(t, traffic)
	defer release()
	result, err := client.Publish(t.Context(), to.NostrPublicKey().Hex(), packet)
	if err == nil || result.Accepted || result.Acknowledged || publications.Load() != 0 {
		t.Fatal("unfunded publication reached transport", result, err)
	}
	if !client.Ready() || capacity.Snapshot().Internet != 1 || traffic.Snapshot().WaitingExchanges != 0 {
		t.Fatal("local byte admission timeout closed a healthy source")
	}
	release()
	result, err = client.Publish(t.Context(), to.NostrPublicKey().Hex(), packet)
	if err != nil || !result.Accepted || result.Acknowledged || publications.Load() != 1 || !client.Ready() {
		t.Fatal("same source could not resume after refund", result, err, publications.Load())
	}
}
