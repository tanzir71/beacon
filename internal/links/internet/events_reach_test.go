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

	"fiatjaf.com/nostr"
	"github.com/coder/websocket"
	"github.com/tanzir71/beacon/internal/app/delivery"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/links/reach"
)

func TestOwnedInternetReachRequiresFreshProtocolAnswerSmoke(t *testing.T) {
	for _, withdrawal := range []string{"source closes", "policy withdrawn"} {
		t.Run(withdrawal, func(t *testing.T) {
			answer, closeSource := make(chan struct{}), make(chan struct{})
			var requests atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				conn, err := websocket.Accept(w, r, nil)
				if err != nil {
					return
				}
				defer func() { _ = conn.CloseNow() }()
				ctx, cancel := context.WithCancel(r.Context())
				defer cancel()
				_, wire, err := conn.Read(ctx)
				if err != nil {
					return
				}
				envelope, err := nostr.ParseMessage(string(wire))
				request, ok := envelope.(*nostr.ReqEnvelope)
				if err != nil || !ok {
					return
				}
				requests.Add(1)
				// Neither a TLS/WSS upgrade, an unrelated EOSE nor a notice answers this
				// invocation's actual private subscription.
				_ = conn.Write(ctx, websocket.MessageText, []byte(`["EOSE","unrelated"]`))
				_ = conn.Write(ctx, websocket.MessageText, []byte(`["NOTICE","connected"]`))
				select {
				case <-answer:
				case <-closeSource:
					return
				case <-ctx.Done():
					return
				}
				eose, _ := (&nostr.EOSEEnvelope{SubscriptionID: request.SubscriptionID}).MarshalJSON()
				if conn.Write(ctx, websocket.MessageText, eose) != nil {
					return
				}
				select {
				case <-closeSource:
				case <-ctx.Done():
				}
			}))
			t.Cleanup(server.Close)
			t.Cleanup(func() {
				select {
				case <-closeSource:
				default:
					close(closeSource)
				}
			})
			roots := x509.NewCertPool()
			roots.AddCert(server.Certificate())
			endpoint := strings.Replace(server.URL, "https:", "wss:", 1) + "/reach/"
			book, _ := internet.ApprovedFixtureRoute(t, endpoint)
			var blocked atomic.Bool
			allowed := func() bool { return !blocked.Load() }
			capacity := policy.NewConnectionBudget()
			store := events.NewService(events.Options{Identity: fixtureIdentity(t), DatabasePath: filepath.Join(t.TempDir(), "events.db"), Policy: func() delivery.Policy {
				if blocked.Load() {
					return delivery.Policy{Mode: "beacon"}
				}
				return delivery.Policy{Mode: "automatic"}
			}, Internet: &events.InternetOptions{Sources: book, Transport: internet.NewFixtureTransport(book, capacity, policy.NewTrafficBudget(), roots, allowed)}})
			if snapshot := store.InternetReachSnapshot(); snapshot.State != reach.Unknown || snapshot.Coverage.Internet || len(snapshot.Evidence) != 0 {
				t.Fatal("constructor supplied reach evidence", snapshot)
			}
			stop := runHistoryStore(t, store)
			waitInternetRuntime(t, store, func(s events.InternetStatus) bool { return s.Ready == 1 && requests.Load() == 1 })
			for range 5 {
				if snapshot := store.InternetReachSnapshot(); snapshot.State != reach.OffGrid || !snapshot.Coverage.Internet || len(snapshot.Evidence) != 0 {
					t.Fatal("bare transport or unrelated reply became Internet evidence", snapshot)
				}
			}
			close(answer)
			deadline := time.Now().Add(2 * time.Second)
			var answeredAt int64
			for {
				snapshot := store.InternetReachSnapshot()
				if snapshot.State == reach.Internet {
					if len(snapshot.Evidence) != 1 || snapshot.Evidence[0].Target != endpoint || snapshot.Evidence[0].Source != reach.InternetRelay || !snapshot.Evidence[0].Answered || snapshot.Evidence[0].Transport != reach.TCP {
						t.Fatal("wrong authenticated endpoint evidence", snapshot)
					}
					answeredAt = snapshot.Evidence[0].At
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("matching answer did not reach the live snapshot", snapshot)
				}
				time.Sleep(time.Millisecond)
			}
			for range 5 {
				snapshot := store.InternetReachSnapshot()
				if snapshot.State != reach.Internet || len(snapshot.Evidence) != 1 || snapshot.Evidence[0].At != answeredAt || snapshot.ValidUntil > answeredAt+int64(reach.FreshFor/time.Second) {
					t.Fatal("snapshot reads renewed the recorded answer", snapshot)
				}
			}
			if withdrawal == "policy withdrawn" {
				blocked.Store(true)
				if snapshot := store.InternetReachSnapshot(); snapshot.State == reach.Internet || len(snapshot.Evidence) != 0 {
					t.Fatal("current policy withdrawal retained reach", snapshot)
				}
			}
			close(closeSource)
			store.RefreshInternet()
			waitInternetRuntime(t, store, func(s events.InternetStatus) bool { return s.Active == 0 })
			if snapshot := store.InternetReachSnapshot(); snapshot.State == reach.Internet || len(snapshot.Evidence) != 0 || capacity.Snapshot().Total != 0 || requests.Load() != 1 {
				t.Fatal("retiring source or snapshot reads retained I/O/evidence", snapshot, requests.Load())
			}
			stop()
			if snapshot := store.InternetReachSnapshot(); snapshot.State != reach.Unknown || snapshot.Coverage.Internet || len(snapshot.Evidence) != 0 {
				t.Fatal("stopped observation owner retained evidence", snapshot)
			}
		})
	}
}
