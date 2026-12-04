package links

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestSiteAllowanceWakesOnlyItsOwnRawTCPSourceSmoke(t *testing.T) {
	budget := policy.NewTrafficBudget()
	refund, ok := budget.Reserve(policy.Internet().SocketBytesMinute)
	if !ok {
		t.Fatal("idle allowance unavailable")
	}
	defer refund(policy.Internet().SocketBytesMinute)
	local, remote := net.Pipe()
	defer remote.Close()
	guard, err := newPeerTCPConn(t.Context(), local, budget, func() bool { return true }, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer guard.Close()
	var source nativeSiteTraffic
	observed := make(chan struct{})
	var once sync.Once
	guard.active = func(size int) (func(int), bool, <-chan struct{}) {
		finish, owned, changed := source.take(size)
		once.Do(func() { close(observed) })
		return finish, owned, changed
	}
	written := make(chan error, 1)
	go func() { _, err := guard.Write([]byte("explicit site bytes")); written <- err }()
	<-observed
	release, err := source.begin(t.Context(), budget)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	_ = remote.SetReadDeadline(time.Now().Add(time.Second))
	got := make([]byte, len("explicit site bytes"))
	if _, err := io.ReadFull(remote, got); err != nil || string(got) != "explicit site bytes" {
		t.Fatal("active source did not wake", string(got), err)
	}
	select {
	case err := <-written:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("active writer did not settle")
	}
	otherLocal, otherRemote := net.Pipe()
	defer otherRemote.Close()
	native := &countedPeerSocket{Conn: otherLocal}
	other, err := newPeerTCPConn(t.Context(), native, budget, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	var unrelated nativeSiteTraffic
	other.active = unrelated.take
	if _, err := other.Write([]byte("unrelated")); err != ErrBusy || native.calls.Load() != 0 {
		t.Fatal("another source borrowed site bytes", err)
	}
	release()
	release()
	if state := budget.Snapshot(); state.SiteTransfers != 0 || state.ActivePendingBytes != 0 || state.PendingBytes != policy.Internet().SocketBytesMinute {
		t.Fatal("site cleanup changed idle ownership", state)
	}
}

func TestGrantedSiteWANDownloadUsesFiniteNativeAllowanceSmoke(t *testing.T) {
	ip := localOffLinkIPv4(t).String()
	for _, transport := range []string{"tcp", "quic-v1"} {
		t.Run(transport, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			client, server := loopbackService(t, transport, nil), loopbackService(t, transport, nil)
			body := bytes.Repeat([]byte("granted site bytes\n"), 32768)
			grant, revoke := context.WithCancel(ctx)
			defer revoke()
			server.opts.ServePeerHTTP = func(ctx context.Context, _ string, w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/site/" && r.URL.Path != "/abort/" {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				owner := ctx
				if r.URL.Path == "/abort/" {
					owner = grant
				}
				if err := w.(*peerhttp.Response).EnableSite(owner); err != nil {
					t.Error("current site grant failed", err)
					return
				}
				w.Header().Set("Content-Length", strconv.Itoa(len(body)))
				if r.URL.Path == "/abort/" {
					_, _ = w.Write(body[:32<<10])
					<-grant.Done()
					return
				}
				_, _ = w.Write(body)
			}
			var books [2]*addressbook.Book
			var stops [2]context.CancelFunc
			var done [2]<-chan error
			for i, service := range []*Service{client, server} {
				book, err := addressbook.Open(ctx, filepath.Join(t.TempDir(), "book.db"), service.opts.Identity)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = book.Close() })
				books[i] = book
				service.opts.Records = &incomingBookFixture{Book: book, allowed: client.opts.Identity.NostrPublicKey().Hex()}
				service.opts.AllowWAN = func() bool { return true }
				service.opts.Traffic = policy.NewTrafficBudget()
				stops[i], done[i] = startTestService(t, service)
			}
			now := time.Now().Add(time.Second)
			clientWire := routeRecord(t, client, []string{listenWANTestAddress(t, client, transport, ip)}, now)
			serverWire := routeRecord(t, server, []string{listenWANTestAddress(t, server, transport, ip)}, now)
			if _, err := books[1].Import(ctx, clientWire, now); err != nil {
				t.Fatal(err)
			}
			if err := server.refreshIngress(ctx, server.scope, [][]byte{clientWire}, now); err != nil {
				t.Fatal(err)
			}
			if _, err := books[0].Import(ctx, serverWire, now); err != nil {
				t.Fatal(err)
			}
			receipt, err := books[0].ReserveDial(ctx, serverWire, time.Now())
			if err != nil || !receipt.Granted() {
				t.Fatal("signed source not admitted", err)
			}
			info, _, _, err := recordIntroduction(serverWire, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if err := client.introduceWithRecord(ctx, client.scope, info, false, serverWire, receipt); err != nil {
				t.Fatal(err)
			}
			public := server.opts.Identity.NostrPublicKey().Hex()
			request, _ := http.NewRequestWithContext(peerhttp.SiteContext(ctx), http.MethodGet, "http://"+public+"/site/", nil)
			response, err := client.RoundTripSiteHTTP(ctx, public, request)
			if err != nil {
				t.Fatal("native site headers", err)
			}
			got, err := io.ReadAll(response.Body)
			_ = response.Body.Close()
			if err != nil || !bytes.Equal(got, body) {
				t.Fatal("native download truncated", len(got), len(body), err)
			}
			for _, service := range []*Service{client, server} {
				snapshot := service.opts.Traffic.Snapshot()
				if snapshot.ActivePayloadBytes <= int64(snapshot.LimitBytes) || snapshot.ActivePayloadBytes+int64(snapshot.PayloadBytes) < int64(len(body)) || snapshot.PayloadBytes+snapshot.PendingBytes > snapshot.LimitBytes || snapshot.RuntimeTransfers != 0 {
					t.Fatal("active site borrowed idle/resource accounting", snapshot)
				}
			}
			request, _ = http.NewRequestWithContext(peerhttp.SiteContext(ctx), http.MethodGet, "http://"+public+"/abort/", nil)
			response, err = client.RoundTripSiteHTTP(ctx, public, request)
			if err != nil {
				t.Fatal("revocable site headers", err)
			}
			var prefix [16]byte
			if _, err := io.ReadFull(response.Body, prefix[:]); err != nil {
				t.Fatal("revocable site prefix", err)
			}
			revoke()
			if tail, err := io.ReadAll(response.Body); err == nil {
				t.Fatal("revoked site claimed a complete body", len(tail))
			}
			_ = response.Body.Close()
			for _, stop := range stops {
				stop()
			}
			for i, joined := range done {
				select {
				case err := <-joined:
					if err != nil {
						t.Fatal(err)
					}
				case <-ctx.Done():
					t.Fatal("native site owner did not join", ctx.Err())
				}
				snapshot := []*Service{client, server}[i].opts.Traffic.Snapshot()
				if snapshot.ActiveTransfers != 0 || snapshot.ActivePendingBytes != 0 || snapshot.PendingBytes != 0 {
					t.Fatal("native site ownership leaked", snapshot)
				}
			}
		})
	}
}
