package internet_test

import (
	"context"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip17"
	"github.com/coder/websocket"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestEventsWSSRevocationJoinsPublicationWaitingForSharedBytes(t *testing.T) {
	id, other := fixtureIdentity(t), fixtureIdentity(t)
	_, wrapped, err := nip17.PrepareMessage(t.Context(), "private paced publication", nil, id.Signer(), other.NostrPublicKey(), nil)
	if err != nil {
		t.Fatal(err)
	}
	packet, err := wrapped.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var publications atomic.Int32
	subscribed := make(chan struct{}, 1)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.CloseNow() }()
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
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
			switch envelope.(type) {
			case *nostr.ReqEnvelope:
				subscribed <- struct{}{}
			case *nostr.EventEnvelope:
				publications.Add(1)
			}
		}
	}))
	defer server.Close()
	book, route := internet.ApprovedFixtureRoute(t, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	capacity, traffic := policy.NewConnectionBudget(), policy.NewTrafficBudget()
	client := events.NewInternetClient(events.InternetClientOptions{Identity: id, Transport: internet.NewFixtureTransport(book, capacity, traffic, roots, func() bool { return true }), KeepaliveAllowed: func() bool { return false }, Receive: func(context.Context, []byte) error { return nil }})
	ctx, cancel := context.WithCancel(t.Context())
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
	case <-subscribed:
	case <-time.After(2 * time.Second):
		t.Fatal("verified WSS subscription not started")
	}
	// Other owners' pending I/O consumes the SAME allowance and never expires.
	// Every held reservation is refunded once; no test-only budget override exists.
	var refunds []struct {
		finish func(int)
		size   int
	}
	defer func() {
		for _, refund := range refunds {
			refund.finish(refund.size)
		}
	}()
	for _, size := range []int{1024, 1} {
		for range policy.Internet().SocketBytesMinute/size + 1 {
			refund, ok := traffic.Reserve(size)
			if !ok {
				break
			}
			refunds = append(refunds, struct {
				finish func(int)
				size   int
			}{refund, size})
		}
	}
	if _, ok := traffic.Reserve(1); ok {
		t.Fatal("fixture did not occupy the remaining shared allowance")
	}
	offered := make(chan error, 1)
	go func() {
		result, err := client.Publish(t.Context(), other.NostrPublicKey().Hex(), packet)
		if result.Accepted || result.Acknowledged {
			err = events.ErrStore
		}
		offered <- err
	}()
	select {
	case err := <-offered:
		t.Fatal("verified stream failed instead of waiting for bytes", err)
	case <-time.After(40 * time.Millisecond):
	}
	if capacity.Snapshot().Internet != 1 || publications.Load() != 0 {
		t.Fatal("allowance wait bypassed socket/byte ownership")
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
		t.Fatal("source revocation did not join its paced WSS stream")
	}
	select {
	case err := <-offered:
		if err == nil {
			t.Fatal("revoked waiting publication succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("Run did not join its waiting publication")
	}
	if capacity.Snapshot().Total != 0 || publications.Load() != 0 {
		t.Fatal("revoked paced publication leaked a backend or network bytes")
	}
}
