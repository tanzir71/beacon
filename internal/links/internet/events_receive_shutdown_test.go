package internet_test

import (
	"context"
	"crypto/x509"
	"database/sql"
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

func TestEventsWSSReceiveErrorDistinguishesOwnerShutdownFromLiveFailure(t *testing.T) {
	for _, mode := range []string{"owner-canceled", "live-store-failure", "operation-timeout"} {
		t.Run(mode, func(t *testing.T) {
			id, sender := fixtureIdentity(t), fixtureIdentity(t)
			_, event, err := nip17.PrepareMessage(t.Context(), "shutdown fixture", nil, sender.Signer(), id.NostrPublicKey(), nil)
			if err != nil {
				t.Fatal(err)
			}
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				conn, err := websocket.Accept(w, r, nil)
				if err != nil {
					return
				}
				defer func() { _ = conn.CloseNow() }()
				ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
				defer cancel()
				_, request, err := conn.Read(ctx)
				if err != nil {
					return
				}
				envelope, err := nostr.ParseMessage(string(request))
				if err != nil {
					t.Error(err)
					return
				}
				subscription, ok := envelope.(*nostr.ReqEnvelope)
				if !ok {
					t.Error("expected the private subscription")
					return
				}
				wire, err := (nostr.EventEnvelope{SubscriptionID: &subscription.SubscriptionID, Event: event}).MarshalJSON()
				if err != nil {
					t.Error(err)
					return
				}
				_ = conn.Write(ctx, websocket.MessageText, wire)
				_, _, _ = conn.Read(ctx)
			}))
			defer server.Close()
			book, route := internet.ApprovedFixtureRoute(t, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
			roots := x509.NewCertPool()
			roots.AddCert(server.Certificate())
			capacity := policy.NewConnectionBudget()
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			received := false
			client := events.NewInternetClient(events.InternetClientOptions{
				Identity: id, Transport: internet.NewFixtureTransport(book, capacity, policy.NewTrafficBudget(), roots, func() bool { return true }),
				KeepaliveAllowed: func() bool { return false },
				Receive: func(operation context.Context, _ []byte) error {
					received = true
					switch mode {
					case "owner-canceled":
						cancel()
						<-operation.Done()
					case "operation-timeout":
						<-operation.Done()
					}
					// database/sql can report an already rolled-back transaction
					// when its owner is canceled during a receive operation.
					return sql.ErrTxDone
				},
			})
			err = client.Run(ctx, route)
			if !received {
				t.Fatal("guarded WSS did not reach the receive boundary", err)
			}
			if mode == "owner-canceled" {
				if err != nil {
					t.Fatal("owner shutdown escaped as a source failure", err)
				}
			} else if !errors.Is(err, sql.ErrTxDone) || ctx.Err() != nil {
				t.Fatal("live receive failure was hidden by operation cleanup", err, ctx.Err())
			}
			if client.Ready() || capacity.Snapshot().Total != 0 {
				t.Fatal("Run returned before joining its reader and socket")
			}
		})
	}
}
