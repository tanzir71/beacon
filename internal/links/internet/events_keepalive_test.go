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

	"github.com/coder/websocket"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestEventsWSSKeepaliveUsesRealJitterAndPausesForIdleBattery(t *testing.T) {
	awake, battery := &atomic.Int32{}, &atomic.Int32{}
	firstPing := make(chan time.Duration, 1)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OnPingReceived: func(context.Context, []byte) bool {
			if r.URL.Path == "/awake/" {
				awake.Add(1)
				select {
				case firstPing <- time.Since(started):
				default:
				}
			} else {
				battery.Add(1)
			}
			return true
		}})
		if err != nil {
			return
		}
		defer func() { _ = conn.CloseNow() }()
		ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
		defer cancel()
		for {
			if _, _, err := conn.Read(ctx); err != nil {
				return
			}
		}
	}))
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 2)
	var clients []*events.InternetClient
	var capacities []*policy.ConnectionBudget
	for _, active := range []bool{true, false} {
		path := "/battery/"
		if active {
			path = "/awake/"
		}
		book, route := internet.ApprovedFixtureRoute(t, strings.Replace(server.URL, "https:", "wss:", 1)+path)
		capacity := policy.NewConnectionBudget()
		client := events.NewInternetClient(events.InternetClientOptions{Identity: fixtureIdentity(t), Transport: internet.NewFixtureTransport(book, capacity, policy.NewTrafficBudget(), roots, func() bool { return true }), KeepaliveAllowed: func() bool { return active }, Receive: func(context.Context, []byte) error { return nil }})
		clients, capacities = append(clients, client), append(capacities, capacity)
		go func() { done <- client.Run(ctx, route) }()
	}
	defer func() {
		cancel()
		for range 2 {
			if err := <-done; err != nil {
				t.Error(err)
			}
		}
		for _, capacity := range capacities {
			if capacity.Snapshot().Total != 0 {
				t.Error("keepalive owner did not join sockets")
			}
		}
	}()
	deadline := time.Now().Add(2 * time.Second)
	for !clients[0].Ready() || !clients[1].Ready() {
		if time.Now().After(deadline) {
			t.Fatal("keepalive clients not ready")
		}
		time.Sleep(time.Millisecond)
	}
	timer := time.NewTimer(31 * time.Second)
	defer timer.Stop()
	select {
	case elapsed := <-firstPing:
		if elapsed < 25*time.Second || elapsed > 31*time.Second {
			t.Fatal("actual keepalive outside jitter window", elapsed)
		}
	case <-timer.C:
		t.Fatal("no actual scheduled keepalive")
	}
	<-timer.C
	if awake.Load() != 1 || battery.Load() != 0 || !clients[0].Ready() || !clients[1].Ready() {
		t.Fatal("idle/battery control or bounded ping ownership failed", awake.Load(), battery.Load())
	}
}
