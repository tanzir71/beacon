package internet_test

import (
	"context"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/links/policy"
)

type keepaliveActivityFixture struct {
	allowed bool
	running atomic.Bool
	starts  atomic.Int32
}

func (a *keepaliveActivityFixture) Run(ctx context.Context) error {
	a.starts.Add(1)
	a.running.Store(true)
	defer a.running.Store(false)
	<-ctx.Done()
	return nil
}
func (a *keepaliveActivityFixture) KeepaliveAllowed() bool { return a.running.Load() && a.allowed }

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
	var stores []*events.Service
	var owners []*keepaliveActivityFixture
	var capacities []*policy.ConnectionBudget
	for _, active := range []bool{true, false} {
		path := "/battery/"
		if active {
			path = "/awake/"
		}
		book, _ := internet.ApprovedFixtureRoute(t, strings.Replace(server.URL, "https:", "wss:", 1)+path)
		capacity := policy.NewConnectionBudget()
		owner := &keepaliveActivityFixture{allowed: active}
		store := events.NewService(events.Options{Identity: fixtureIdentity(t), DatabasePath: filepath.Join(t.TempDir(), "messages.db"), Internet: &events.InternetOptions{Sources: book, Transport: internet.NewFixtureTransport(book, capacity, policy.NewTrafficBudget(), roots, func() bool { return true }), Activity: owner}})
		stores, owners, capacities = append(stores, store), append(owners, owner), append(capacities, capacity)
		go func() { done <- store.Run(ctx) }()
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
		for _, owner := range owners {
			if owner.running.Load() || owner.starts.Load() != 1 {
				t.Error("Events did not join its sole activity owner")
			}
		}
	}()
	deadline := time.Now().Add(2 * time.Second)
	for stores[0].InternetStatus().Ready != 1 || stores[1].InternetStatus().Ready != 1 {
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
	if awake.Load() != 1 || battery.Load() != 0 || stores[0].InternetStatus().Ready != 1 || stores[1].InternetStatus().Ready != 1 {
		t.Fatal("idle/battery control or bounded ping ownership failed", awake.Load(), battery.Load())
	}
}
