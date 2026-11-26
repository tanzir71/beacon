package internet_test

import (
	"bytes"
	"context"
	"crypto/x509"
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

func TestEventsWSSClosesMalformedBinaryOversizedAndOverflowingInput(t *testing.T) {
	for _, mode := range []string{"malformed", "binary", "oversized", "oversized-json", "unfinished-frame", "overflow", "repeated-auth", "auth-missing"} {
		t.Run(mode, func(t *testing.T) {
			id, sender := fixtureIdentity(t), fixtureIdentity(t)
			_, event, err := nip17.PrepareMessage(t.Context(), "private", nil, sender.Signer(), id.NostrPublicKey(), nil)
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
				subscription := envelope.(*nostr.ReqEnvelope).SubscriptionID
				switch mode {
				case "malformed":
					_ = conn.Write(ctx, websocket.MessageText, []byte("not JSON"))
				case "binary":
					_ = conn.Write(ctx, websocket.MessageBinary, []byte("[]"))
				case "oversized":
					_ = conn.Write(ctx, websocket.MessageText, bytes.Repeat([]byte{'x'}, int(policy.Internet().WSMessageBytes)+1))
				case "oversized-json":
					wire, _ := (nostr.NoticeEnvelope(strings.Repeat("x", int(policy.Internet().WSMessageBytes)+1))).MarshalJSON()
					_ = conn.Write(ctx, websocket.MessageText, wire)
				case "unfinished-frame":
					writer, err := conn.Writer(ctx, websocket.MessageText)
					if err != nil {
						return
					}
					_, _ = writer.Write(bytes.Repeat([]byte{'x'}, 16384))
					<-ctx.Done() // Never finish the started message body.
				case "overflow":
					wire, _ := (nostr.EventEnvelope{SubscriptionID: &subscription, Event: event}).MarshalJSON()
					for range policy.Internet().WSIncoming + 3 {
						if err := conn.Write(ctx, websocket.MessageText, wire); err != nil {
							break
						}
					}
				case "repeated-auth":
					challenge := "one challenge only"
					wire, _ := (nostr.AuthEnvelope{Challenge: &challenge}).MarshalJSON()
					_ = conn.Write(ctx, websocket.MessageText, wire)
					_ = conn.Write(ctx, websocket.MessageText, wire)
				case "auth-missing":
					wire, _ := (nostr.ClosedEnvelope{SubscriptionID: subscription, Reason: "auth-required: missing challenge"}).MarshalJSON()
					_ = conn.Write(ctx, websocket.MessageText, wire)
				}
				_, _, _ = conn.Read(ctx)
			}))
			defer server.Close()
			book, route := internet.ApprovedFixtureRoute(t, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
			roots := x509.NewCertPool()
			roots.AddCert(server.Certificate())
			capacity := policy.NewConnectionBudget()
			client := events.NewInternetClient(events.InternetClientOptions{Identity: id, Transport: internet.NewFixtureTransport(book, capacity, policy.NewTrafficBudget(), roots, func() bool { return true }), KeepaliveAllowed: func() bool { return false }, Receive: func(ctx context.Context, _ []byte) error { <-ctx.Done(); return ctx.Err() }})
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			if err := client.Run(ctx, route); err == nil {
				t.Fatal("hostile input did not terminate the source")
			}
			if client.Ready() || capacity.Snapshot().Total != 0 {
				t.Fatal("hostile source left live resources")
			}
		})
	}
}
