package internet_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip17"
	"fiatjaf.com/nostr/nip42"
	"github.com/coder/websocket"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestEventsWSSAuthenticatesOnceAndRejectsWrongPublicationOK(t *testing.T) {
	id, other := fixtureIdentity(t), fixtureIdentity(t)
	_, wrapped, err := nip17.PrepareMessage(t.Context(), "private", nil, id.Signer(), other.NostrPublicKey(), nil)
	if err != nil {
		t.Fatal(err)
	}
	packet, err := json.Marshal(wrapped)
	if err != nil {
		t.Fatal(err)
	}
	authed := make(chan struct{}, 1)
	var endpoint string
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.CloseNow() }()
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		challenge := "bounded challenge"
		auth, _ := (nostr.AuthEnvelope{Challenge: &challenge}).MarshalJSON()
		_ = conn.Write(ctx, websocket.MessageText, auth)
		authenticated := false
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
				if !authenticated {
					closed, _ := (nostr.ClosedEnvelope{SubscriptionID: message.SubscriptionID, Reason: "auth-required: sign in"}).MarshalJSON()
					_ = conn.Write(ctx, websocket.MessageText, closed)
				} else {
					select {
					case authed <- struct{}{}:
					default:
					}
				}
			case *nostr.AuthEnvelope:
				pub, err := nip42.ValidateAuthEvent(message.Event, challenge, endpoint)
				if err != nil || pub != id.NostrPublicKey() || message.Event.Tags.Find("relay")[1] != endpoint {
					t.Error("SDK auth did not bind exact source and identity", err)
					return
				}
				authenticated = true
				ok, _ := (nostr.OKEnvelope{EventID: message.Event.ID, OK: true}).MarshalJSON()
				_ = conn.Write(ctx, websocket.MessageText, ok)
			case *nostr.EventEnvelope:
				wrong := wrapped.ID
				wrong[0] ^= 1
				fake, _ := (nostr.OKEnvelope{EventID: wrong, OK: true}).MarshalJSON()
				_ = conn.Write(ctx, websocket.MessageText, fake)
				no, _ := (nostr.OKEnvelope{EventID: message.Event.ID, OK: false, Reason: "restricted: fixture"}).MarshalJSON()
				_ = conn.Write(ctx, websocket.MessageText, no)
			}
		}
	}))
	server.TLS = &tls.Config{MinVersion: tls.VersionTLS13}
	server.StartTLS()
	defer server.Close()
	endpoint = strings.Replace(server.URL, "https:", "wss:", 1) + "/inbox/"
	book, route := internet.ApprovedFixtureRoute(t, endpoint)
	connections := policy.NewConnectionBudget()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	client := events.NewInternetClient(events.InternetClientOptions{Identity: id, Transport: internet.NewFixtureTransport(book, connections, policy.NewTrafficBudget(), roots, func() bool { return true }), KeepaliveAllowed: func() bool { return false }, Receive: func(context.Context, []byte) error { return nil }})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- client.Run(ctx, route); close(done) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
		if connections.Snapshot().Total != 0 {
			t.Error("unjoined source socket")
		}
	}()
	select {
	case <-authed:
	case <-time.After(2 * time.Second):
		t.Fatal("bounded SDK authentication did not complete")
	}
	result, err := client.Publish(t.Context(), other.NostrPublicKey().Hex(), packet)
	if err == nil || result.Accepted || result.Acknowledged {
		t.Fatal("wrong OK ID or negative response became acceptance", result, err)
	}
	if _, err := book.SetSeedEnabled(t.Context(), route.ListKey, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("source revocation did not join client")
	}
}

func TestEventsWSSBlockedPolicyCreatesNoSocket(t *testing.T) {
	id := fixtureIdentity(t)
	hits := &atomic.Int32{}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits.Add(1); w.WriteHeader(http.StatusForbidden) }))
	defer server.Close()
	book, route := internet.ApprovedFixtureRoute(t, strings.Replace(server.URL, "https:", "wss:", 1))
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	connections := policy.NewConnectionBudget()
	client := events.NewInternetClient(events.InternetClientOptions{Identity: id, Transport: internet.NewFixtureTransport(book, connections, policy.NewTrafficBudget(), roots, func() bool { return false }), KeepaliveAllowed: func() bool { return false }, Receive: func(context.Context, []byte) error { return nil }})
	if err := client.Run(t.Context(), route); err == nil {
		t.Fatal("blocked policy connected")
	}
	if hits.Load() != 0 || connections.Snapshot().Total != 0 || client.Ready() {
		t.Fatal("blocked policy started transport")
	}
}
