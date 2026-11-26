package internet_test

import (
	"context"
	"crypto/x509"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"github.com/coder/websocket"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestTwoEventsStoresDeliverCiphertextAndRecipientReceiptViaGuardedWSS(t *testing.T) {
	// A bounded protocol fixture stores outer ciphertext only and duplicates live
	// arrivals. It makes no retention or deployment claim about a public service.
	var hub sync.Mutex
	subscribers := map[*websocket.Conn]string{}
	stored := map[nostr.ID]nostr.Event{}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { hub.Lock(); delete(subscribers, conn); hub.Unlock(); _ = conn.CloseNow() }()
		ctx, cancel := context.WithTimeout(r.Context(), 7*time.Second)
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
			switch message := envelope.(type) {
			case *nostr.ReqEnvelope:
				if len(message.Filters) != 1 || len(message.Filters[0].Tags["p"]) != 1 {
					t.Error("unbounded query")
					return
				}
				recipient := message.Filters[0].Tags["p"][0]
				hub.Lock()
				subscribers[conn] = recipient
				var history []nostr.Event
				for _, event := range stored {
					if message.Filters[0].Matches(event) {
						history = append(history, event)
					}
				}
				hub.Unlock()
				for _, event := range history {
					id := message.SubscriptionID
					packet, _ := (nostr.EventEnvelope{SubscriptionID: &id, Event: event}).MarshalJSON()
					_ = conn.Write(ctx, websocket.MessageText, packet)
				}
				packet, _ := (nostr.EOSEEnvelope{SubscriptionID: message.SubscriptionID}).MarshalJSON()
				_ = conn.Write(ctx, websocket.MessageText, packet)
			case *nostr.EventEnvelope:
				if message.Kind != 1059 || !message.VerifySignature() || strings.Contains(message.Content, "private across WSS") {
					t.Error("fixture received plaintext or invalid public data")
					return
				}
				hub.Lock()
				if len(stored) >= 32 {
					hub.Unlock()
					t.Error("fixture ciphertext quota")
					return
				}
				stored[message.ID] = message.Event
				var targets []*websocket.Conn
				for target, recipient := range subscribers {
					if message.Tags.FindWithValue("p", recipient) != nil {
						targets = append(targets, target)
					}
				}
				hub.Unlock()
				ok, _ := (nostr.OKEnvelope{EventID: message.ID, OK: true}).MarshalJSON()
				_ = conn.Write(ctx, websocket.MessageText, ok)
				id := "beacon-private"
				packet, _ := (nostr.EventEnvelope{SubscriptionID: &id, Event: message.Event}).MarshalJSON()
				for _, target := range targets {
					for range 2 {
						_ = target.Write(ctx, websocket.MessageText, packet)
					}
				}
			}
		}
	}))
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 4)
	var clients []*events.InternetClient
	var stores []*events.Service
	var capacities []*policy.ConnectionBudget
	var publicKeys []string
	for range 2 {
		id := fixtureIdentity(t)
		publicKeys = append(publicKeys, id.NostrPublicKey().Hex())
		book, route := internet.ApprovedFixtureRoute(t, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
		connections := policy.NewConnectionBudget()
		var client *events.InternetClient
		store := events.NewService(events.Options{Identity: id, DatabasePath: filepath.Join(t.TempDir(), "messages.db"), Paths: func(_ context.Context, _ string) ([]events.DeliveryPath, error) {
			return []events.DeliveryPath{{Kind: events.PathInternet, Deliver: client.Publish}}, nil
		}})
		client = events.NewInternetClient(events.InternetClientOptions{Identity: id, Transport: internet.NewFixtureTransport(book, connections, policy.NewTrafficBudget(), roots, func() bool { return true }), KeepaliveAllowed: func() bool { return false }, Receive: func(ctx context.Context, packet []byte) error {
			_, err := store.ReceiveVia(ctx, events.PathInternet, packet)
			return err
		}})
		clients, stores, capacities = append(clients, client), append(stores, store), append(capacities, connections)
		go func() { done <- store.Run(ctx) }()
		go func() { done <- client.Run(ctx, route) }()
	}
	defer func() {
		cancel()
		for range 4 {
			if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
				t.Error(err)
			}
		}
		for _, capacity := range capacities {
			if capacity.Snapshot().Total != 0 {
				t.Error("WSS owner returned before socket cleanup")
			}
		}
	}()
	deadline := time.Now().Add(6 * time.Second)
	for !stores[0].Ready() || !stores[1].Ready() || !clients[0].Ready() || !clients[1].Ready() {
		if time.Now().After(deadline) {
			t.Fatal("local WSS participants not ready")
		}
		time.Sleep(time.Millisecond)
	}
	// The real services prepare, queue, receive, persist and consume controls.
	outgoing, err := stores[0].Send(t.Context(), publicKeys[1], "private across WSS")
	if err != nil {
		t.Fatal(err)
	}
	for {
		sent, sentErr := stores[0].Messages(t.Context(), publicKeys[1])
		arrived, arrivedErr := stores[1].Messages(t.Context(), publicKeys[0])
		if sentErr != nil || arrivedErr != nil {
			t.Fatal(sentErr, arrivedErr)
		}
		if len(sent) == 1 && sent[0].Status == "delivered" && len(arrived) == 1 {
			if sent[0].ID != outgoing.ID || sent[0].ConfirmedAt == 0 || sent[0].FirstPath != events.PathInternet || len(sent[0].Receipts) != 1 || arrived[0].ID != outgoing.ID || arrived[0].Body != "private across WSS" || arrived[0].Path != string(events.PathInternet) {
				t.Fatal("missing authenticated end-to-end arrival evidence", sent, arrived)
			}
			returns, err := stores[1].PendingReceipts(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if len(returns) == 0 {
				break
			} // Requires sender-signed terminal proof, not public OK.
		}
		if len(sent) > 1 || len(arrived) > 1 {
			t.Fatal("duplicate ciphertext created another chat row")
		}
		if time.Now().After(deadline) {
			t.Fatal("recipient-signed receipt did not confirm actual WSS delivery", sent, arrived)
		}
		time.Sleep(time.Millisecond)
	}
}
