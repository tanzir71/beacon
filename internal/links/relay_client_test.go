package links

import (
	"bytes"
	"context"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
)

// Suppress background target selection in this smoke fixture. Transport,
// reservation, signed receipt and accepted-contact admission are production code.
type relaySmokeBook struct{ *addressbook.Book }

func (*relaySmokeBook) ReserveDial(context.Context, []byte, time.Time) (*addressbook.DialReservation, error) {
	return nil, nil
}
func (*relaySmokeBook) IncomingAllowed(string) bool { return true }

func TestGuardedRelayClientSmoke(t *testing.T) {
	for _, withdrawal := range []string{"relay", "destination", "stalled-fallback"} {
		t.Run(withdrawal, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
			defer cancel()
			payload := []byte("opaque signed-event fixture through a guarded circuit")
			received := make(chan []byte, 1)
			server, a := loopbackService(t, "tcp", nil), loopbackService(t, "tcp", nil)
			b := loopbackService(t, "tcp", func(_ context.Context, _ string, data []byte) error {
				received <- bytes.Clone(data)
				return nil
			})
			books := make(map[*Service]*relaySmokeBook)
			for _, service := range []*Service{server, a, b} {
				book, err := addressbook.Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), service.opts.Identity)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = book.Close() })
				books[service] = &relaySmokeBook{Book: book}
				service.opts.Records = books[service]
				service.opts.AllowWAN = func() bool { return true }
			}
			permission := lighthouse.NewSession()
			t.Cleanup(permission.Close)
			if err := permission.Enable(ctx, lighthouse.Relay, true); err != nil {
				t.Fatal(err)
			}
			server.opts.Lighthouse = permission
			startTestService(t, server)
			startTestService(t, a)
			startTestService(t, b)
			relayWire, err := server.LocalRecord(ctx)
			if err != nil {
				t.Fatal(err)
			}
			unknownRelay := ma.StringCast(server.scope.h.Addrs()[0].String() + "/p2p/" + server.scope.localID.String() + "/p2p-circuit")
			if a.scope.gater.permitsRoute(unknownRelay) || a.scope.gater.InterceptAddrDial(b.scope.localID, unknownRelay) {
				t.Fatal("a destination path introduced an unapproved relay")
			}
			for _, service := range []*Service{a, b} {
				if _, err := books[service].Import(ctx, relayWire, time.Now()); err != nil {
					t.Fatal(err)
				}
				if err := service.ConnectLAN(ctx, server.scope.localID.String(), server.Addresses()); err != nil {
					t.Fatal(err)
				}
			}
			wait := func(description string, ready func() bool) {
				t.Helper()
				for !ready() {
					select {
					case <-ctx.Done():
						t.Fatal(description, ctx.Err())
					case <-time.After(5 * time.Millisecond):
					}
				}
			}
			wait("automatic SDK reservation", func() bool {
				return a.scope.relayClient.publicationCandidate() != nil && b.scope.relayClient.publicationCandidate() != nil
			})
			for _, service := range []*Service{a, b} {
				found := false
				for _, address := range service.Addresses() {
					found = found || strings.Contains(address, "/p2p-circuit/p2p/"+service.scope.localID.String())
				}
				if !found {
					t.Fatal("live reservation missing from bounded self publication")
				}
			}
			sign := func(service *Service, addresses []string, issued time.Time) []byte {
				t.Helper()
				wire, err := addressbook.Sign(ctx, service.opts.Identity, addressbook.Record{
					PublicKey: service.opts.Identity.NostrPublicKey().Hex(), PeerID: service.scope.localID.String(),
					Addresses: addresses, Roles: []string{}, IssuedAt: issued.Unix(), ExpiresAt: issued.Add(time.Hour).Unix(),
				}, time.Now())
				if err != nil {
					t.Fatal(err)
				}
				return wire
			}
			now := time.Now()
			aWire := sign(a, []string{a.scope.relayClient.publicationCandidate().String() + "/p2p/" + a.scope.localID.String()}, now)
			bAddresses := []string{b.scope.relayClient.publicationCandidate().String() + "/p2p/" + b.scope.localID.String()}
			var stalled atomic.Int32
			if withdrawal == "stalled-fallback" {
				for range 3 {
					listener, err := net.Listen("tcp4", "127.0.0.1:0")
					if err != nil {
						t.Fatal(err)
					}
					done := make(chan struct{})
					go func() {
						defer close(done)
						conn, err := listener.Accept()
						if err == nil {
							stalled.Add(1)
							<-ctx.Done() // Accept TCP but never answer Noise negotiation.
							_ = conn.Close()
						}
					}()
					t.Cleanup(func() { _ = listener.Close(); <-done })
					bAddresses = append(bAddresses, "/ip4/127.0.0.1/tcp/"+strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)+"/p2p/"+b.scope.localID.String())
				}
			}
			bWire := sign(b, bAddresses, now)
			if _, err := books[b].Import(ctx, aWire, now); err != nil {
				t.Fatal(err)
			}
			if err := b.refreshIngress(ctx, b.scope, [][]byte{aWire}, now); err != nil {
				t.Fatal(err)
			}
			if _, err := books[a].Import(ctx, bWire, now); err != nil {
				t.Fatal(err)
			}
			info, _, _, err := recordIntroduction(bWire, now)
			if err != nil {
				t.Fatal(err)
			}
			receipt, err := books[a].Book.ReserveDial(ctx, bWire, now)
			if err != nil {
				t.Fatal(err)
			}
			started := time.Now()
			if err := a.introduceWithRecord(ctx, a.scope, info, false, bWire, receipt); err != nil {
				t.Fatal("guarded circuit greeting", err)
			}
			if withdrawal == "stalled-fallback" && (stalled.Load() != 2 || time.Since(started) >= requestTimeout) {
				t.Fatal("stalled direct addresses displaced the circuit from its admission window", stalled.Load(), time.Since(started))
			}
			conns := a.scope.h.Network().ConnsToPeer(b.scope.localID)
			if len(conns) != 1 || !conns[0].Stat().Limited || !strings.Contains(conns[0].RemoteMultiaddr().String(), "/p2p-circuit") || a.scope.h.Network().Connectedness(b.scope.localID) != network.Limited {
				t.Fatal("smoke silently substituted a direct or unrestricted connection", conns)
			}
			if err := a.Send(ctx, b.opts.Identity.NostrPublicKey().Hex(), payload); err != nil {
				t.Fatal("relayed Beacon delivery/ACK", err)
			}
			status := a.LighthouseSnapshot()
			if !status.Valid() || !status.RelayClient.Available || !status.RelayClient.Reserved || status.RelayClient.Circuits != 1 || status.Active {
				t.Fatal("client path was confused with public relay permission", status)
			}
			select {
			case actual := <-received:
				if !bytes.Equal(actual, payload) {
					t.Fatal("relayed payload changed")
				}
			case <-ctx.Done():
				t.Fatal("relayed payload missing")
			}
			// Replace one independently signed source while data could still flow.
			changed := b
			if withdrawal == "relay" {
				changed = server
			}
			replacement := sign(changed, []string{changed.scope.h.Addrs()[0].String() + "/p2p/" + changed.scope.localID.String()}, now.Add(time.Second))
			if _, err := books[a].Import(ctx, replacement, time.Now()); err != nil {
				t.Fatal(err)
			}
			wait("withdrawn source closed existing circuit", conns[0].IsClosed)
			if _, err := a.scope.h.NewStream(network.WithNoDial(network.WithAllowLimitedConn(ctx, "withdrawn smoke"), "no replacement dialing"), b.scope.localID, deliveryProtocol); err == nil {
				t.Fatal("withdrawn source still opened a data stream")
			}
			if withdrawal == "relay" && a.scope.relayClient.publicationCandidate() != nil {
				t.Fatal("revoked relay reservation remained advertised")
			}
		})
	}
}
