package links

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/links/reach"
)

type nativeIngressBook struct {
	*heldNativeSeedBook
	public  string
	consent atomic.Bool
}

func (b *nativeIngressBook) IncomingAllowed(public string) bool {
	return public == b.public && b.consent.Load()
}

func TestIncomingDomesticBeaconTCPQUICSmoke(t *testing.T) {
	for _, protocol := range []string{"tcp", "quic-v1", "control-tcp", "control-quic-v1"} {
		t.Run(protocol, func(t *testing.T) {
			publicControl := strings.HasPrefix(protocol, "control-")
			protocol = strings.TrimPrefix(protocol, "control-")
			ip := localOffLinkIPv4(t).String()
			a, book := recordTestService(t, protocol)
			b, remoteBook := recordTestService(t, protocol)
			observer, _ := recordTestService(t, "tcp")
			permission := lighthouse.NewSession()
			t.Cleanup(permission.Close)
			if err := permission.Enable(t.Context(), lighthouse.Observation, true); err != nil {
				t.Fatal(err)
			}
			observer.opts.Lighthouse, observer.opts.AllowWAN = permission, func() bool { return true }
			startTestService(t, observer)
			observerAddress := listenWANTestAddress(t, observer, "tcp", ip)
			source := &nativeIngressBook{heldNativeSeedBook: &heldNativeSeedBook{Book: book, observer: observer.opts.Identity.NostrPublicKey().Hex()}, public: b.opts.Identity.NostrPublicKey().Hex()}
			source.consent.Store(!publicControl)
			a.opts.Records = source
			if publicControl {
				publicPermission := lighthouse.NewSession()
				t.Cleanup(publicPermission.Close)
				if err := publicPermission.Enable(t.Context(), lighthouse.Observation, true); err != nil {
					t.Fatal(err)
				}
				a.opts.Lighthouse = publicPermission
				a.opts.ServePeerHTTP = func(_ context.Context, public string, w http.ResponseWriter, _ *http.Request) {
					if public != source.public {
						t.Error("HTTP identity changed", public)
					}
					_, _ = io.WriteString(w, "handed-off site")
				}
			}
			b.opts.Records = &incomingBookFixture{Book: remoteBook, allowed: a.opts.Identity.NostrPublicKey().Hex()}
			var internet atomic.Bool
			internet.Store(!publicControl)
			a.opts.AllowWAN, a.opts.AllowOutbound = internet.Load, func() bool { return true }
			b.opts.AllowWAN = func() bool { return true }
			a.observationPrivateForTest = true
			var received, replied atomic.Int32
			entered, canceled := make(chan struct{}), make(chan struct{})
			a.opts.Receive = func(_ context.Context, public string, body []byte) error {
				if public != source.public || string(body) != "incoming Beacon" {
					t.Error("incoming payload changed", public, string(body))
				}
				received.Add(1)
				return nil
			}
			if publicControl {
				normalReceive := a.opts.Receive
				a.opts.Receive = func(ctx context.Context, public string, body []byte) error {
					if string(body) == "owned private work" {
						close(entered)
						<-ctx.Done()
						close(canceled)
						return ctx.Err()
					}
					return normalReceive(ctx, public, body)
				}
			}
			b.opts.Receive = func(_ context.Context, public string, body []byte) error {
				if public != a.opts.Identity.NostrPublicKey().Hex() || string(body) != "Beacon reply" {
					t.Error("reply changed", public, string(body))
				}
				replied.Add(1)
				return nil
			}
			now := time.Now()
			// The signed listening ports deliberately differ from the real incoming
			// source port. Only the exact introduced identity/IP can carry scope.
			introduced := fmt.Sprintf("/ip4/%s/tcp/1/p2p/%s", ip, b.opts.Identity.PeerID())
			manifest := addressbook.SeedManifest{Version: 3, ID: "incoming-native", Name: "Incoming native topology", IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix(), ReachFrom: []string{netip.PrefixFrom(netip.MustParseAddr(ip), 32).String()}, Entries: []addressbook.SeedEntry{
				{PublicKey: source.observer, PeerID: observer.opts.Identity.PeerID().String(), Addresses: []string{observerAddress}, Roles: []string{lighthouse.Observation}, ReachScope: "domestic"},
				{PublicKey: source.public, PeerID: b.opts.Identity.PeerID().String(), Addresses: []string{introduced}, Roles: []string{lighthouse.Rendezvous}, ReachScope: "domestic"},
			}}
			wire, err := addressbook.CreateSeedBundle(t.Context(), testIdentity(t), manifest, now)
			if err != nil {
				t.Fatal(err)
			}
			review, err := addressbook.ReviewSeedBundle(wire, now)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := book.ImportSeedBundle(t.Context(), wire, review.Digest, now); err != nil {
				t.Fatal(err)
			}
			startTestService(t, a)
			serverAddress := listenWANTestAddress(t, a, protocol, ip)
			startTestService(t, b)
			wait := func(label string, ready func() bool) {
				t.Helper()
				deadline := time.Now().Add(5 * time.Second)
				for !ready() {
					if time.Now().After(deadline) {
						t.Fatal(label, a.Peers(), a.DialSnapshot())
					}
					time.Sleep(time.Millisecond)
				}
			}
			wait("observer unavailable", func() bool { return a.ReachSnapshot().State == reach.Country })
			internet.Store(false)
			a.RefreshPolicy()
			serverRecord := routeRecord(t, a, []string{serverAddress}, now)
			if _, err := remoteBook.Import(t.Context(), serverRecord, now); err != nil {
				t.Fatal(err)
			}
			introduce := func() {
				t.Helper()
				receipt, err := remoteBook.ReserveDial(t.Context(), serverRecord, time.Now())
				if err != nil || !receipt.Granted() {
					t.Fatal("missing signed dial", err)
				}
				info, _, _, err := recordIntroduction(serverRecord, time.Now())
				if err != nil {
					t.Fatal(err)
				}
				if err := b.introduceWithRecord(t.Context(), b.scope, info, false, serverRecord, receipt); err != nil {
					t.Fatal("incoming Beacon-only connection refused", err)
				}
			}
			var controlID string
			if publicControl {
				introduce()
				connections := a.scope.h.Network().ConnsToPeer(b.opts.Identity.PeerID())
				if len(connections) != 1 {
					t.Fatal("public control socket missing", connections)
				}
				conn := connections[0]
				controlID = conn.ID()
				control := a.scope.gater.establishedNativeSource(conn.RemoteMultiaddr(), conn.LocalMultiaddr())
				if control == nil || !control.publicControl || control.personalSource() != nil || a.scope.gater.privateReceptionAllowed(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr()) {
					t.Fatal("public role manufactured personal source")
				}
				if err := b.SendVia(t.Context(), "internet", a.opts.Identity.NostrPublicKey().Hex(), []byte("incoming Beacon")); err == nil || received.Load() != 0 {
					t.Fatal("public role accepted private traffic before consent", err)
				}
			}
			clientRecord := routeRecord(t, b, []string{fmt.Sprintf("/ip4/%s/tcp/2/p2p/%s", ip, b.opts.Identity.PeerID())}, now)
			if _, err := book.Import(t.Context(), clientRecord, now); err != nil {
				t.Fatal(err)
			}
			if publicControl {
				if err := a.refreshIngress(t.Context(), a.scope, [][]byte{clientRecord}, time.Now()); err != nil {
					t.Fatal(err)
				}
				conn := a.scope.h.Network().ConnsToPeer(b.opts.Identity.PeerID())[0]
				if a.scope.gater.privateReceptionAllowed(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr()) {
					t.Fatal("signed record alone manufactured personal consent")
				}
				source.consent.Store(true)
			}
			a.RefreshPolicy()
			wait("actual record router did not admit the incoming source", func() bool {
				return a.scope.gater.incomingPeer(b.opts.Identity.PeerID(), ma.StringCast(fmt.Sprintf("/ip4/%s/tcp/2", ip))) != nil
			})
			if !publicControl {
				introduce()
			} else {
				wait("record owner did not hand off control socket", func() bool {
					connections := a.scope.h.Network().ConnsToPeer(b.opts.Identity.PeerID())
					return len(connections) == 1 && connections[0].ID() == controlID && a.scope.gater.privateReceptionAllowed(connections[0].RemotePeer(), connections[0].RemoteMultiaddr(), connections[0].LocalMultiaddr())
				})
			}
			if err := b.SendVia(t.Context(), "internet", a.opts.Identity.NostrPublicKey().Hex(), []byte("incoming Beacon")); err != nil {
				t.Fatal(err)
			}
			if err := a.SendVia(t.Context(), "beacon", source.public, []byte("Beacon reply")); err != nil {
				t.Fatal("incoming connection could not return over Beacon", err)
			}
			if publicControl {
				request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://peer/", nil)
				if err != nil {
					t.Fatal(err)
				}
				response, err := b.RoundTripPeerHTTP(t.Context(), "internet", a.opts.Identity.NostrPublicKey().Hex(), request)
				if err != nil {
					t.Fatal("handed-off socket refused private site", err)
				}
				body, err := io.ReadAll(response.Body)
				_ = response.Body.Close()
				if err != nil || string(body) != "handed-off site" {
					t.Fatal("private site response changed", string(body), err)
				}
			}
			if err := a.SendVia(t.Context(), "internet", source.public, []byte("wrong lane")); err == nil {
				t.Fatal("incoming Beacon path leaked into Internet lane")
			}
			connections := a.scope.h.Network().ConnsToPeer(b.opts.Identity.PeerID())
			if len(connections) != 1 || connections[0].Stat().Direction != network.DirInbound {
				t.Fatal("fixture did not use incoming connection", connections)
			}
			conn := connections[0]
			if family := a.scope.gater.connectionFamily(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr()); family != "beacon" {
				t.Fatal("incoming scope lost", family)
			}
			wrongLocal := ma.StringCast("/ip4/127.0.0.1/tcp/1")
			if a.scope.gater.privateReceptionAllowed(conn.RemotePeer(), conn.RemoteMultiaddr(), wrongLocal) || a.scope.gater.connectionFamily(conn.RemotePeer(), conn.RemoteMultiaddr(), wrongLocal) != "internet" {
				t.Fatal("another local socket borrowed incoming scope")
			}
			if protocol == "quic-v1" {
				wrongSocket, err := a.scope.gater.listenQUICUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = wrongSocket.Close() }()
				remote, _, _ := policy.DirectEndpoint(conn.RemoteMultiaddr())
				if n, err := wrongSocket.WriteTo([]byte("wrong incoming source"), &net.UDPAddr{IP: net.IP(remote.Addr().AsSlice()), Port: int(remote.Port())}); n != 0 || err == nil {
					t.Fatal("wrong UDP socket borrowed incoming source", n, err)
				}
			}
			if received.Load() != 1 || replied.Load() != 1 || a.DialSnapshot().Counts.ApprovedSeed != 1 || a.InternetConnectionCount() != 0 {
				t.Fatal("incoming source lost delivery/admission accounting", received.Load(), replied.Load(), a.DialSnapshot())
			}
			if publicControl {
				done := make(chan error, 1)
				go func() {
					done <- b.SendVia(t.Context(), "internet", a.opts.Identity.NostrPublicKey().Hex(), []byte("owned private work"))
				}()
				select {
				case <-entered:
				case <-time.After(3 * time.Second):
					t.Fatal("private operation did not enter its source epoch")
				}
				if protocol == "quic-v1" {
					replacement := routeRecord(t, b, []string{fmt.Sprintf("/ip4/%s/tcp/3/p2p/%s", ip, b.opts.Identity.PeerID())}, now.Add(time.Second))
					if _, err := book.Import(t.Context(), replacement, time.Now()); err != nil {
						t.Fatal(err)
					}
				} else {
					source.consent.Store(false)
					a.RefreshPolicy()
				}
				select {
				case <-canceled:
				case <-time.After(3 * time.Second):
					t.Fatal("retired personal epoch did not cancel private application work")
				}
				select {
				case err := <-done:
					if err == nil {
						t.Fatal("retired private work reported successful delivery")
					}
				case <-time.After(3 * time.Second):
					t.Fatal("retired private stream did not join")
				}
				if !a.scope.gater.publicObservation() {
					t.Fatal("fixture withdrew public role instead of personal source")
				}
			}
			source.consent.Store(false)
			if err := a.SendVia(t.Context(), "beacon", source.public, []byte("withdrawn")); err == nil {
				t.Fatal("withdrawn session consent retained private access")
			}
			a.RefreshPolicy()
			wait("withdrawn incoming source did not retire", func() bool { return len(a.scope.h.Network().ConnsToPeer(b.opts.Identity.PeerID())) == 0 })
		})
	}
}
