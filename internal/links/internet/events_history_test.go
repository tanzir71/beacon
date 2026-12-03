package internet_test

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip17"
	"fiatjaf.com/nostr/nip77"
	"fiatjaf.com/nostr/nip77/negentropy"
	"fiatjaf.com/nostr/nip77/negentropy/storage/vector"
	"github.com/coder/websocket"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/links/policy"
)

type historyFixture struct {
	mu             sync.Mutex
	stored         map[nostr.ID]nostr.Event
	fetched        []nostr.ID
	publications   int
	mode           string
	opened         chan struct{}
	live           *nostr.Event
	closed         chan struct{}
	forwardLive    bool
	subscribers    map[*websocket.Conn][]string
	lifetime       time.Duration
	heldRecipients bool
}

// This bounded local fixture intentionally drops ALL live notifications and
// deduplicates publication. Only retained-set reconciliation can recover them.
func (h *historyFixture) serve(t *testing.T, w http.ResponseWriter, r *http.Request) {
	h.serveDroppingRecipient(t, w, r, "")
}

// A selected fixture endpoint can stop answering one recipient's publications
// while keeping its existing authenticated stream and other traffic healthy.
func (h *historyFixture) serveDroppingRecipient(t *testing.T, w http.ResponseWriter, r *http.Request, recipient string) {
	h.serveWithRecipientFault(t, w, r, recipient, "")
}

func (h *historyFixture) serveWithRecipientFault(t *testing.T, w http.ResponseWriter, r *http.Request, recipient, suppressLive string) {
	h.mu.Lock()
	mode := h.mode
	live := h.live
	h.mu.Unlock()
	fetchedHere := 0
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer func() { _ = conn.CloseNow() }()
	defer func() { h.mu.Lock(); delete(h.subscribers, conn); h.mu.Unlock() }()
	lifetime := h.lifetime
	if lifetime == 0 {
		lifetime = 20 * time.Second
	}
	ctx, cancel := context.WithTimeout(r.Context(), lifetime)
	defer cancel()
	recipientBound := func(filter nostr.Filter) bool {
		keys := filter.Tags["p"]
		if !h.heldRecipients {
			return len(keys) == 1
		}
		if len(keys) == 0 || len(keys) > events.MaxPhoneGuests+1 || !slices.IsSorted(keys) || len(slices.Compact(slices.Clone(keys))) != len(keys) {
			return false
		}
		for _, key := range keys {
			public, err := nostr.PubKeyFromHex(key)
			if err != nil || public.Hex() != key {
				return false
			}
		}
		return true
	}
	var protocol *negentropy.Negentropy
	var protocolID string
	defer func() {
		if protocol != nil {
			protocol.Abort()
		}
	}()
	write := func(envelope nostr.Envelope) error {
		wire, err := envelope.MarshalJSON()
		if err != nil {
			return err
		}
		return conn.Write(ctx, websocket.MessageText, wire)
	}
	for {
		_, wire, err := conn.Read(ctx)
		if err != nil {
			return
		}
		envelope, err := nostr.ParseMessage(string(wire))
		if err != nil {
			envelope = nip77.ParseNegMessage(string(wire))
		}
		switch message := envelope.(type) {
		case *nip77.OpenEnvelope:
			if mode == "disabled-notice" {
				notice := nostr.NoticeEnvelope("ERROR: bad msg: negentropy disabled")
				if err := write(&notice); err != nil {
					return
				}
				continue
			}
			if h.opened != nil {
				select {
				case h.opened <- struct{}{}:
				default:
				}
			}
			if mode == "stall" {
				continue
			}
			if mode == "oversized-neg" {
				_ = write(&nip77.MessageEnvelope{SubscriptionID: message.SubscriptionID, Message: strings.Repeat("61", 4097)})
				continue
			}
			if len(message.Filter.Kinds) != 1 || message.Filter.Kinds[0] != 1059 || len(message.Filter.Tags) != 1 || !recipientBound(message.Filter) || len(message.Filter.IDs) != 0 || message.Filter.Limit != 0 || message.Filter.Since != 0 || message.Filter.Until != 0 {
				t.Error("history query widened or time-cursored")
				return
			}
			if mode == "unsupported" {
				_ = write(&nip77.ErrorEnvelope{SubscriptionID: message.SubscriptionID, Reason: "blocked: fixture"})
				continue
			}
			data := vector.New()
			h.mu.Lock()
			for _, event := range h.stored {
				if message.Filter.Matches(event) {
					data.Insert(event.CreatedAt, event.ID)
				}
			}
			h.mu.Unlock()
			data.Seal()
			if protocol != nil {
				protocol.Abort()
			}
			protocol, protocolID = negentropy.New(data, 4096, false, false), message.SubscriptionID
			reply, err := protocol.Reconcile(message.Message)
			if err != nil {
				t.Error(err)
				return
			}
			if err := write(&nip77.MessageEnvelope{SubscriptionID: protocolID, Message: reply}); err != nil {
				return
			}
		case *nip77.MessageEnvelope:
			if protocol == nil || message.SubscriptionID != protocolID {
				t.Error("unowned SDK round")
				return
			}
			reply, err := protocol.Reconcile(message.Message)
			if err != nil {
				t.Error(err)
				return
			}
			if err := write(&nip77.MessageEnvelope{SubscriptionID: protocolID, Message: reply}); err != nil {
				return
			}
		case *nip77.CloseEnvelope:
			if protocol != nil {
				protocol.Abort()
				protocol = nil
			}
			if h.closed != nil {
				select {
				case h.closed <- struct{}{}:
				default:
				}
			}
		case *nostr.ReqEnvelope:
			if len(message.Filters) != 1 {
				t.Error("unbounded filter set")
				return
			}
			filter := message.Filters[0]
			if message.SubscriptionID == "beacon-private" {
				if !recipientBound(filter) {
					t.Error("live subscription widened beyond owned recipient bound")
					return
				}
				if h.forwardLive && filter.Tags["p"][0] != suppressLive {
					h.mu.Lock()
					if h.subscribers == nil {
						h.subscribers = make(map[*websocket.Conn][]string)
					}
					h.subscribers[conn] = slices.Clone(filter.Tags["p"])
					h.mu.Unlock()
				}
				if !filter.LimitZero || filter.Limit != 0 {
					t.Error("history mode redownloaded an initial page")
					return
				}
				if live != nil {
					id := message.SubscriptionID
					if err := write(&nostr.EventEnvelope{SubscriptionID: &id, Event: *live}); err != nil {
						return
					}
				}
			} else {
				fetchedHere++
				if len(filter.IDs) != 1 || filter.Limit != 1 || len(filter.Kinds) != 1 || filter.Kinds[0] != 1059 || len(filter.Tags) != 1 || !recipientBound(filter) {
					t.Error("history fetch was not exact and recipient-bound")
					return
				}
				h.mu.Lock()
				event, exists := h.stored[filter.IDs[0]]
				h.fetched = append(h.fetched, filter.IDs[0])
				h.mu.Unlock()
				if mode == "disconnect-after-first" && fetchedHere > 1 {
					return
				}
				if exists && filter.Matches(event) && mode != "missing-packet" {
					id := message.SubscriptionID
					if err := write(&nostr.EventEnvelope{SubscriptionID: &id, Event: event}); err != nil {
						return
					}
				}
			}
			if err := write(&nostr.EOSEEnvelope{SubscriptionID: message.SubscriptionID}); err != nil {
				return
			}
		case *nostr.CloseEnvelope:
		case *nostr.EventEnvelope:
			if message.Kind != 1059 || message.ID != message.GetID() || !message.VerifySignature() {
				t.Error("invalid public fixture packet")
				return
			}
			if recipient != "" && message.Tags.ContainsAny("p", []string{recipient}) {
				continue
			}
			h.mu.Lock()
			if len(h.stored) >= events.MaxMessages {
				h.mu.Unlock()
				t.Error("fixture quota")
				return
			}
			h.stored[message.ID] = message.Event
			h.publications++
			var targets []*websocket.Conn
			if h.forwardLive {
				for socket, recipients := range h.subscribers {
					if message.Tags.ContainsAny("p", recipients) {
						targets = append(targets, socket)
					}
				}
			}
			h.mu.Unlock()
			for _, socket := range targets {
				id := "beacon-private"
				wire, err := (&nostr.EventEnvelope{SubscriptionID: &id, Event: message.Event}).MarshalJSON()
				if err != nil {
					t.Error(err)
					return
				}
				if socket.Write(ctx, websocket.MessageText, wire) != nil {
					h.mu.Lock()
					delete(h.subscribers, socket)
					h.mu.Unlock()
					_ = socket.CloseNow()
				}
			}
			if err := write(&nostr.OKEnvelope{EventID: message.ID, OK: true}); err != nil {
				return
			}
		default:
			t.Error("unexpected history fixture envelope")
			return
		}
	}
}

func runHistoryStore(t *testing.T, store *events.Service) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- store.Run(ctx) }()
	var once sync.Once
	stop := func() {
		once.Do(func() {
			cancel()
			if err := <-done; err != nil {
				t.Error(err)
			}
		})
	}
	t.Cleanup(stop)
	deadline := time.Now().Add(2 * time.Second)
	for !store.Ready() {
		if time.Now().After(deadline) {
			t.Fatal("history store not ready")
		}
		time.Sleep(time.Millisecond)
	}
	return stop
}

func TestEventsWSSHistoryResumesCommittedSetAfterDisconnectAndStoreRestart(t *testing.T) {
	a, b := fixtureIdentity(t), fixtureIdentity(t)
	hub := &historyFixture{stored: make(map[nostr.ID]nostr.Event), mode: "disconnect-after-first"}
	for index := range 2 {
		_, event, err := nip17.PrepareMessage(t.Context(), "resume packet "+strconv.Itoa(index), nil, a.Signer(), b.NostrPublicKey(), nil)
		if err != nil {
			t.Fatal(err)
		}
		hub.stored[event.ID] = event
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hub.serve(t, w, r) }))
	defer server.Close()
	database := filepath.Join(t.TempDir(), "messages.db")
	store := events.NewService(events.Options{Identity: b, DatabasePath: database})
	stop := runHistoryStore(t, store)
	runHistoryClient(t, b, store, server, true)
	source := strings.Replace(server.URL, "https:", "wss:", 1) + "/inbox/"
	partial, err := store.InternetInventory(t.Context(), source)
	if err != nil || len(partial) != 1 {
		t.Fatal("interrupted sync lost or overstated committed progress", partial, err)
	}
	stop()
	hub.mu.Lock()
	hub.mode = ""
	hub.mu.Unlock()
	restarted := events.NewService(events.Options{Identity: b, DatabasePath: database})
	runHistoryStore(t, restarted)
	runHistoryClient(t, b, restarted, server, false)
	items, err := restarted.InternetInventory(t.Context(), source)
	if err != nil || len(items) != 2 {
		t.Fatal("restart did not complete exact remaining set", items, err)
	}
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if len(hub.fetched) != 3 || hub.fetched[2] == partial[0].ID || hub.fetched[2] != hub.fetched[1] {
		t.Fatal("restart downloaded acknowledged history instead of the interrupted item", hub.fetched)
	}
}

func runHistoryClient(t *testing.T, id *identity.Identity, store *events.Service, server *httptest.Server, wantFailure bool) *events.InternetClient {
	t.Helper()
	book, route := internet.ApprovedFixtureRoute(t, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	capacity := policy.NewConnectionBudget()
	client := events.NewInternetClient(events.InternetClientOptions{Identity: id, History: store, Transport: internet.NewFixtureTransport(book, capacity, policy.NewTrafficBudget(), roots, func() bool { return true }), KeepaliveAllowed: func() bool { return false }})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- client.Run(ctx, route) }()
	t.Cleanup(func() {
		cancel()
		err := <-done
		if err != nil && !wantFailure {
			t.Error(err)
		}
		if capacity.Snapshot().Total != 0 {
			t.Error("history owner leaked sockets")
		}
	})
	deadline := time.Now().Add(8 * time.Second)
	for !client.Reconciled() {
		if wantFailure {
			select {
			case err := <-done:
				if err == nil {
					t.Fatal("unqualified history succeeded")
				}
				done <- nil
				return client
			default:
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("history reconciliation did not reach terminal proof")
		}
		time.Sleep(time.Millisecond)
	}
	if wantFailure {
		t.Fatal("unqualified source obtained a history completion")
	}
	return client
}

func TestEventsWSSRecoversBeyondTwoHundredSameSecondPacketsWithoutRedownloadingKnownSet(t *testing.T) {
	hub := &historyFixture{stored: make(map[nostr.ID]nostr.Event)}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hub.serve(t, w, r) }))
	defer server.Close()
	a, b := fixtureIdentity(t), fixtureIdentity(t)
	store := events.NewService(events.Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "messages.db")})
	runHistoryStore(t, store)
	source := strings.Replace(server.URL, "https:", "wss:", 1) + "/inbox/"
	at := nostr.Timestamp(time.Now().Add(-24 * time.Hour).Unix())
	var missing nostr.ID
	var retained []nostr.Event
	for index := range events.QueryLimit + 1 {
		_, event, err := nip17.PrepareMessage(t.Context(), "retained packet "+strconv.Itoa(index), nil, a.Signer(), b.NostrPublicKey(), func(event *nostr.Event) { event.CreatedAt = at })
		if err != nil {
			t.Fatal(err)
		}
		retained = append(retained, event)
	}
	slices.SortFunc(retained, func(a, b nostr.Event) int { return strings.Compare(a.ID.Hex(), b.ID.Hex()) })
	for index, event := range retained {
		hub.stored[event.ID] = event
		if index < events.QueryLimit {
			packet, _ := event.MarshalJSON()
			if err := store.ReceiveInternet(t.Context(), source, packet); err != nil {
				t.Fatal(err)
			}
		} else {
			missing = event.ID
		}
	}
	client := runHistoryClient(t, b, store, server, false)
	items, err := store.InternetInventory(t.Context(), source)
	if err != nil || len(items) != events.QueryLimit+1 {
		t.Fatal("full retained set not committed", len(items), err)
	}
	hub.mu.Lock()
	fetched := append([]nostr.ID(nil), hub.fetched...)
	hub.mu.Unlock()
	if len(fetched) != 1 || fetched[0] != missing {
		t.Fatal("history skipped a same-second ID or redownloaded known packets", fetched)
	}
	if err := client.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if len(hub.fetched) != 1 {
		t.Fatal("completed source inventory did not suppress redownload")
	}
}

func TestEventsWSSDisabledNegentropyKeepsLivePrivateDeliveryWithoutSnapshotClaim(t *testing.T) {
	a, b := fixtureIdentity(t), fixtureIdentity(t)
	hub := &historyFixture{stored: map[nostr.ID]nostr.Event{}, mode: "disabled-notice", forwardLive: true}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hub.serve(t, w, r) }))
	defer server.Close()
	capacity, traffic := policy.NewConnectionBudget(), policy.NewTrafficBudget()
	t.Cleanup(func() {
		if capacity.Snapshot().Total != 0 {
			t.Error("live-only source leaked sockets")
		}
	})
	var clients []*events.InternetClient
	var stores []*events.Service
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for _, id := range []*identity.Identity{a, b} {
		store := events.NewService(events.Options{Identity: id, DatabasePath: filepath.Join(t.TempDir(), "messages.db")})
		runHistoryStore(t, store)
		stores = append(stores, store)
		book, route := internet.ApprovedFixtureRoute(t, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
		roots := x509.NewCertPool()
		roots.AddCert(server.Certificate())
		client := events.NewInternetClient(events.InternetClientOptions{Identity: id, History: store, Transport: internet.NewFixtureTransport(book, capacity, traffic, roots, func() bool { return true }), KeepaliveAllowed: func() bool { return false }})
		invocation, stop := context.WithCancel(ctx)
		done := make(chan error, 1)
		go func() { done <- client.Run(invocation, route) }()
		t.Cleanup(func() {
			stop()
			if err := <-done; err != nil {
				t.Error(err)
			}
		})
		for !client.RetainedSetUnavailable() || !client.Ready() {
			select {
			case <-ctx.Done():
				t.Fatal("explicit disabled sync retired private reader")
			case <-time.After(time.Millisecond):
			}
		}
		if client.Reconciled() {
			t.Fatal("disabled sync qualified a retained set")
		}
		clients = append(clients, client)
	}
	_, wrapped, err := nip17.PrepareMessage(ctx, "live private delivery survives optional sync refusal", nil, a.Signer(), b.NostrPublicKey(), nil)
	if err != nil {
		t.Fatal(err)
	}
	packet, err := json.Marshal(wrapped)
	if err != nil {
		t.Fatal(err)
	}
	value, err := clients[0].Publish(ctx, b.NostrPublicKey().Hex(), packet)
	if err != nil || !value.Accepted || value.Acknowledged {
		t.Fatal("relay acceptance changed semantics", value, err)
	}
	for {
		messages, err := stores[1].Messages(ctx, a.NostrPublicKey().Hex())
		if err != nil {
			t.Fatal(err)
		}
		if len(messages) == 1 && messages[0].Body == "live private delivery survives optional sync refusal" {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("live message did not commit")
		case <-time.After(time.Millisecond):
		}
	}
	for _, client := range clients {
		if !client.Ready() || !client.RetainedSetUnavailable() || client.Reconciled() {
			t.Fatal("live arrival fabricated complete history evidence")
		}
	}
}

func TestEventsWSSDoesNotQualifyUnsupportedOrIncompleteHistory(t *testing.T) {
	for _, mode := range []string{"unsupported", "missing-packet", "oversized-neg"} {
		t.Run(mode, func(t *testing.T) {
			a, b := fixtureIdentity(t), fixtureIdentity(t)
			_, event, err := nip17.PrepareMessage(t.Context(), "must really be consumed", nil, a.Signer(), b.NostrPublicKey(), nil)
			if err != nil {
				t.Fatal(err)
			}
			hub := &historyFixture{stored: map[nostr.ID]nostr.Event{event.ID: event}, mode: mode}
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hub.serve(t, w, r) }))
			defer server.Close()
			store := events.NewService(events.Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "messages.db")})
			runHistoryStore(t, store)
			client := runHistoryClient(t, b, store, server, true)
			if client.Reconciled() {
				t.Fatal("EOSE or refusal became consumed-set proof")
			}
			items, err := store.InternetInventory(t.Context(), strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
			if err != nil || len(items) != 0 {
				t.Fatal("missing packet advanced durable progress", err)
			}
		})
	}
}

func TestEventsWSSRevocationJoinsStalledHistoryAndRejectsOverlappingOwner(t *testing.T) {
	id := fixtureIdentity(t)
	hub := &historyFixture{stored: make(map[nostr.ID]nostr.Event), mode: "stall", opened: make(chan struct{}, 1)}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hub.serve(t, w, r) }))
	defer server.Close()
	store := events.NewService(events.Options{Identity: id, DatabasePath: filepath.Join(t.TempDir(), "messages.db")})
	runHistoryStore(t, store)
	book, route := internet.ApprovedFixtureRoute(t, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	capacity := policy.NewConnectionBudget()
	client := events.NewInternetClient(events.InternetClientOptions{Identity: id, History: store, Transport: internet.NewFixtureTransport(book, capacity, policy.NewTrafficBudget(), roots, func() bool { return true }), KeepaliveAllowed: func() bool { return false }})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- client.Run(ctx, route) }()
	joined := false
	defer func() {
		cancel()
		if !joined {
			if err := <-done; err != nil {
				t.Error(err)
			}
		}
	}()
	select {
	case <-hub.opened:
	case <-time.After(2 * time.Second):
		t.Fatal("SDK history exchange not started")
	}
	if err := client.Reconcile(t.Context()); !errors.Is(err, events.ErrBusy) {
		t.Fatal("overlapping reconciliation entered same connection", err)
	}
	if _, err := book.SetSeedEnabled(t.Context(), route.ListKey, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		joined = true
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("revocation did not join stalled history")
	}
	if client.Reconciled() || capacity.Snapshot().Total != 0 || !store.Ready() {
		t.Fatal("history revocation leaked transport or stopped Events")
	}
}

func TestEventsWSSHistoryRecoversReceiptExchangeWhenLiveNotificationsAreLost(t *testing.T) {
	hub := &historyFixture{stored: make(map[nostr.ID]nostr.Event)}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hub.serve(t, w, r) }))
	defer server.Close()
	a, b := fixtureIdentity(t), fixtureIdentity(t)
	var senderClient, receiverClient *events.InternetClient
	sender := events.NewService(events.Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "a.db"), Paths: func(context.Context, string) ([]events.DeliveryPath, error) {
		return []events.DeliveryPath{{Kind: events.PathInternet, Deliver: senderClient.Publish}}, nil
	}})
	receiver := events.NewService(events.Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db"), Paths: func(context.Context, string) ([]events.DeliveryPath, error) {
		return []events.DeliveryPath{{Kind: events.PathInternet, Deliver: receiverClient.Publish}}, nil
	}})
	runHistoryStore(t, sender)
	runHistoryStore(t, receiver)
	senderClient = runHistoryClient(t, a, sender, server, false)
	receiverClient = runHistoryClient(t, b, receiver, server, false)
	message, err := sender.Send(t.Context(), b.NostrPublicKey().Hex(), "recover the entire private receipt exchange")
	if err != nil {
		t.Fatal(err)
	}
	waitStored := func(count int) {
		t.Helper()
		deadline := time.Now().Add(6 * time.Second)
		for {
			hub.mu.Lock()
			ready := len(hub.stored) >= count
			hub.mu.Unlock()
			if ready {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal("real worker did not publish its canonical packet", count)
			}
			time.Sleep(time.Millisecond)
		}
	}
	waitStored(1)
	packets, err := sender.WrappedEvents(t.Context())
	if err != nil || len(packets) != 1 {
		t.Fatal(err)
	}
	result, err := senderClient.Publish(t.Context(), b.NostrPublicKey().Hex(), packets[0])
	if err != nil || !result.Accepted || result.Acknowledged {
		t.Fatal("deduplicated forwarding invented delivery", result, err)
	}
	before, err := sender.Messages(t.Context(), b.NostrPublicKey().Hex())
	if err != nil || len(before) != 1 || before[0].Status != "queued" {
		t.Fatal("lost live notification became delivery", before, err)
	}
	if err := receiverClient.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	waitStored(2)
	if err := senderClient.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	waitStored(3)
	if err := receiverClient.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	after, err := sender.Messages(t.Context(), b.NostrPublicKey().Hex())
	if err != nil || len(after) != 1 || after[0].ID != message.ID || after[0].Status != "delivered" || after[0].FirstPath != events.PathInternet || len(after[0].Receipts) != 1 {
		t.Fatal("recovered receipt did not authenticate delivery", after, err)
	}
	arrived, err := receiver.Messages(t.Context(), a.NostrPublicKey().Hex())
	if err != nil || len(arrived) != 1 || arrived[0].ID != message.ID {
		t.Fatal("history/control replay changed chat", arrived, err)
	}
	returns, err := receiver.PendingReceipts(t.Context())
	if err != nil || len(returns) != 0 {
		t.Fatal("recovered signed terminal did not retire return", err)
	}
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if len(hub.stored) != 3 || hub.publications < 4 || len(hub.fetched) != 3 {
		t.Fatal("fixture did not exercise retained-only recovery and duplicate publication", len(hub.stored), hub.publications, len(hub.fetched))
	}
}
