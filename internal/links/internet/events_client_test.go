package internet_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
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

func fixtureIdentity(t *testing.T) *identity.Identity {
	t.Helper()
	id, err := identity.Open(filepath.Join(t.TempDir(), "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestEventsWSSUsesRealGuardAndSDKWithoutClaimingDeviceDelivery(t *testing.T) {
	sender, recipient := fixtureIdentity(t), fixtureIdentity(t)
	_, wrapped, err := nip17.PrepareMessage(t.Context(), "private fixture", nil, sender.Signer(), recipient.NostrPublicKey(), nil)
	if err != nil {
		t.Fatal(err)
	}
	packet, err := json.Marshal(wrapped)
	if err != nil {
		t.Fatal(err)
	}
	store := events.NewService(events.Options{Identity: recipient, DatabasePath: filepath.Join(t.TempDir(), "messages.db")})
	storeCtx, stopStore := context.WithCancel(t.Context())
	storeDone := make(chan error, 1)
	go func() { storeDone <- store.Run(storeCtx) }()
	defer func() {
		stopStore()
		if err := <-storeDone; err != nil {
			t.Error(err)
		}
	}()
	readyUntil := time.Now().Add(2 * time.Second)
	for !store.Ready() && time.Now().Before(readyUntil) {
		time.Sleep(time.Millisecond)
	}
	if !store.Ready() {
		t.Fatal("Events store not ready")
	}
	received := make(chan []byte, 1)
	requests, publications := &atomic.Int32{}, &atomic.Int32{}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/inbox/" || r.TLS.Version != tls.VersionTLS13 {
			t.Error("signed path or TLS changed")
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.CloseNow() }()
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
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
				requests.Add(1)
				if len(message.Filters) != 1 || len(message.Filters[0].Kinds) != 1 || message.Filters[0].Kinds[0] != 1059 || len(message.Filters[0].Tags["p"]) != 1 || message.Filters[0].Tags["p"][0] != recipient.NostrPublicKey().Hex() {
					t.Error("subscription widened")
				}
				id := message.SubscriptionID
				eventWire, _ := (nostr.EventEnvelope{SubscriptionID: &id, Event: wrapped}).MarshalJSON()
				_ = conn.Write(ctx, websocket.MessageText, eventWire)
				eose, _ := (nostr.EOSEEnvelope{SubscriptionID: id}).MarshalJSON()
				_ = conn.Write(ctx, websocket.MessageText, eose)
			case *nostr.EventEnvelope:
				publications.Add(1)
				if message.ID != wrapped.ID || message.Content == "private fixture" {
					t.Error("publication changed ciphertext or event")
				}
				ok, _ := (nostr.OKEnvelope{EventID: message.Event.ID, OK: true}).MarshalJSON()
				_ = conn.Write(ctx, websocket.MessageText, ok)
			}
		}
	}))
	server.TLS = &tls.Config{MinVersion: tls.VersionTLS13}
	server.StartTLS()
	defer server.Close()
	book, route := internet.ApprovedFixtureRoute(t, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
	connections := policy.NewConnectionBudget()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	transport := internet.NewFixtureTransport(book, connections, policy.NewTrafficBudget(), roots, func() bool { return true })
	client := events.NewInternetClient(events.InternetClientOptions{Identity: recipient, Transport: transport, KeepaliveAllowed: func() bool { return false }, Receive: func(ctx context.Context, wire []byte) error {
		if _, err := store.ReceiveVia(ctx, events.PathInternet, wire); err != nil {
			return err
		}
		received <- append([]byte(nil), wire...)
		return nil
	}})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- client.Run(ctx, route) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
		if connections.Snapshot().Total != 0 {
			t.Error("Run returned before retiring its sockets")
		}
	}()
	deadline := time.NewTimer(2 * time.Second)
	defer deadline.Stop()
	select {
	case wire := <-received:
		var event nostr.Event
		if err := json.Unmarshal(wire, &event); err != nil || event.ID != wrapped.ID {
			t.Fatal("received event changed", err)
		}
	case <-deadline.C:
		t.Fatal("guarded WSS did not receive the SDK gift wrap")
	}
	for !client.Ready() {
		select {
		case <-deadline.C:
			t.Fatal("client not ready")
		default:
			time.Sleep(time.Millisecond)
		}
	}
	result, err := client.Publish(t.Context(), recipient.NostrPublicKey().Hex(), packet)
	if err != nil || !result.Accepted || result.Acknowledged {
		t.Fatal("public OK became device confirmation", result, err)
	}
	if requests.Load() != 1 || publications.Load() != 1 || connections.Snapshot().Internet != 1 {
		t.Fatal("unexpected protocol/socket ownership")
	}
	messages, err := store.Messages(t.Context(), sender.NostrPublicKey().Hex())
	if err != nil || len(messages) != 1 || messages[0].Body != "private fixture" || messages[0].Path != string(events.PathInternet) {
		t.Fatal("actual recipient store did not commit Internet arrival", messages, err)
	}
	returns, err := store.PendingReceipts(t.Context())
	if err != nil || len(returns) != 1 {
		t.Fatal("ordinary relay acceptance retired a recipient return", err)
	}
}
