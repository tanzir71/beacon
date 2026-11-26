package internet_test

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip17"
	"github.com/coder/websocket"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestEventsWSSBoundsConcurrentOffersAndJoinsPendingPublisher(t *testing.T) {
	id, recipient := fixtureIdentity(t), fixtureIdentity(t)
	_, event, err := nip17.PrepareMessage(t.Context(), "private", nil, id.Signer(), recipient.NostrPublicKey(), nil)
	if err != nil {
		t.Fatal(err)
	}
	packet, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	published := make(chan struct{}, 1)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
				return
			}
			if _, ok := envelope.(*nostr.EventEnvelope); ok {
				select {
				case published <- struct{}{}:
				default:
				}
			}
		}
	}))
	defer server.Close()
	book, route := internet.ApprovedFixtureRoute(t, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	capacity := policy.NewConnectionBudget()
	client := events.NewInternetClient(events.InternetClientOptions{Identity: id, Transport: internet.NewFixtureTransport(book, capacity, policy.NewTrafficBudget(), roots, func() bool { return true }), KeepaliveAllowed: func() bool { return false }, Receive: func(context.Context, []byte) error { return nil }})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- client.Run(ctx, route); close(done) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	deadline := time.Now().Add(2 * time.Second)
	for !client.Ready() {
		if time.Now().After(deadline) {
			t.Fatal("client not ready")
		}
		time.Sleep(time.Millisecond)
	}
	if err := client.Run(t.Context(), route); !errors.Is(err, events.ErrBusy) {
		t.Fatal("overlapping invocation admitted", err)
	}
	offered := make(chan error, 1)
	go func() {
		_, err := client.Publish(t.Context(), recipient.NostrPublicKey().Hex(), packet)
		offered <- err
	}()
	select {
	case <-published:
	case <-time.After(time.Second):
		t.Fatal("publication did not enter actual socket")
	}
	if result, err := client.Publish(t.Context(), recipient.NostrPublicKey().Hex(), packet); !errors.Is(err, events.ErrBusy) || result.Accepted {
		t.Fatal("concurrent publication queue grew", result, err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-offered:
		if err == nil {
			t.Fatal("lost OK became acceptance")
		}
	case <-time.After(time.Second):
		t.Fatal("Run returned before joining its publisher")
	}
	if capacity.Snapshot().Total != 0 {
		t.Fatal("pending publication leaked actual connection")
	}
}
