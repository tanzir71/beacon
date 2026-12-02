package links

import (
	"context"
	"fmt"
	"net"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/p2p/transport/tcpreuse"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/policy"
)

type incomingBookFixture struct {
	*addressbook.Book
	allowed string
}

func (b *incomingBookFixture) IncomingAllowed(public string) bool { return public == b.allowed }

// This fixture drives routing explicitly so a background reconnect cannot spend
// the receipt being tested at the transport admission boundary.
func (b *incomingBookFixture) Records(ctx context.Context, _ time.Time) ([][]byte, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func listenWANTestAddress(t *testing.T, service *Service, protocol, ip string) string {
	t.Helper()
	suffix := "tcp/0"
	if protocol == "quic-v1" {
		suffix = "udp/0/quic-v1"
	}
	if err := service.scope.h.Network().Listen(ma.StringCast(fmt.Sprintf("/ip4/%s/%s", ip, suffix))); err != nil {
		t.Fatal(err)
	}
	for _, address := range service.scope.h.Network().ListenAddresses() {
		value, err := address.ValueForProtocol(ma.P_IP4)
		if err == nil && value == ip {
			return address.String() + "/p2p/" + service.opts.Identity.PeerID().String()
		}
	}
	t.Fatal("owned wider-network listener missing")
	return ""
}

func TestApprovedWANSeedRoutesUseTheActualSchedulerAndRevokeTheirConnection(t *testing.T) {
	ip := localOffLinkIPv4(t).String()
	for _, protocol := range []string{"tcp", "quic-v1"} {
		t.Run(protocol, func(t *testing.T) {
			a := loopbackService(t, protocol, nil)
			b := loopbackService(t, protocol, func(context.Context, string, []byte) error { return nil })
			var books [2]*addressbook.Book
			for index, service := range []*Service{a, b} {
				book, err := addressbook.Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), service.opts.Identity)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = book.Close() })
				books[index] = book
				service.opts.Records = &incomingBookFixture{Book: book, allowed: a.opts.Identity.NostrPublicKey().Hex()}
				service.opts.AllowWAN = func() bool { return true }
			}
			startTestService(t, b)
			server := listenWANTestAddress(t, b, protocol, ip)
			// The incoming permission binds the signed source IP; the native
			// outbound socket has its own ephemeral source port.
			now := time.Now()
			client := routeRecord(t, a, []string{fmt.Sprintf("/ip4/%s/tcp/1/p2p/%s", ip, a.opts.Identity.PeerID())}, now)
			if _, err := books[1].Import(t.Context(), client, now); err != nil {
				t.Fatal(err)
			}
			if err := b.refreshIngress(t.Context(), b.scope, [][]byte{client}, now); err != nil {
				t.Fatal(err)
			}
			_, review := approvedSeedRoute(t, books[0], b, []string{server})
			if records, err := books[0].Records(t.Context(), now); err != nil || len(records) != 0 {
				t.Fatal("curator approval invented a subject-signed record", err)
			}
			startTestService(t, a)
			deadline := time.Now().Add(5 * time.Second)
			for len(a.Peers()) == 0 {
				if time.Now().After(deadline) {
					t.Fatal("approved wider-network seed was never scheduled", a.DialSnapshot())
				}
				time.Sleep(time.Millisecond)
			}
			if got := a.DialSnapshot().Counts; got.ApprovedSeed != 1 || got.SignedRecord != 0 || got.LANDiscovery != 0 || got.Explicit != 0 {
				t.Fatal("automatic WAN routing lost its exact approval provenance", got)
			}
			if err := a.SendVia(t.Context(), "internet", b.opts.Identity.NostrPublicKey().Hex(), []byte("Actual approved WAN route")); err != nil {
				t.Fatal(err)
			}
			if state, err := books[0].WANBudget(t.Context(), time.Now()); err != nil || state.AdmittedHour != 1 {
				t.Fatal("automatic route bypassed shared destination admission", state, err)
			}
			if contacts, err := books[0].Contacts(t.Context()); err != nil || len(contacts) != 0 {
				t.Fatal("routing granted human trust", err)
			}
			if _, err := books[0].SetSeedEnabled(t.Context(), review.Key, false, time.Now()); err != nil {
				t.Fatal(err)
			}
			deadline = time.Now().Add(time.Second)
			for a.opts.Connections.Snapshot().PeerInternet != 0 {
				if time.Now().After(deadline) {
					t.Fatal("withdrawing approval did not retire the actual WAN socket")
				}
				time.Sleep(time.Millisecond)
			}
		})
	}
}

func TestSignedWANConnectionsUseSharedGuardsAndSessionPermission(t *testing.T) {
	ip := localOffLinkIPv4(t)
	for _, protocol := range []string{"tcp", "quic-v1"} {
		for _, consent := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/consent-%t", protocol, consent), func(t *testing.T) {
				received := make(chan string, 1)
				a := loopbackService(t, protocol, nil)
				b := loopbackService(t, protocol, func(_ context.Context, _ string, payload []byte) error {
					received <- string(payload)
					return nil
				})
				books := make([]*incomingBookFixture, 2)
				traffic := make([]*policy.TrafficBudget, 2)
				var allowWAN [2]atomic.Bool
				for index, service := range []*Service{a, b} {
					book, err := addressbook.Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), service.opts.Identity)
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { _ = book.Close() })
					books[index] = &incomingBookFixture{Book: book}
					if consent && index == 1 {
						books[index].allowed = a.opts.Identity.NostrPublicKey().Hex()
					}
					traffic[index] = policy.NewTrafficBudget()
					service.opts.Records = books[index]
					service.opts.Traffic = traffic[index]
					allowWAN[index].Store(true)
					service.opts.AllowWAN = allowWAN[index].Load
					if index == 1 {
						service.opts.AllowOutbound = func() bool { return false }
					}
					startTestService(t, service)
				}
				wideAddress := func(service *Service) string {
					t.Helper()
					return listenWANTestAddress(t, service, protocol, ip.String())
				}
				now := time.Now().Add(time.Second)
				clientWire := routeRecord(t, a, []string{wideAddress(a)}, now)
				serverWire := routeRecord(t, b, []string{wideAddress(b)}, now)
				if _, err := books[1].Import(t.Context(), clientWire, now); err != nil {
					t.Fatal(err)
				}
				if err := b.refreshIngress(t.Context(), b.scope, [][]byte{clientWire}, now); err != nil {
					t.Fatal(err)
				}
				if _, err := books[0].Import(t.Context(), serverWire, now); err != nil {
					t.Fatal(err)
				}
				receipt, err := books[0].ReserveDial(t.Context(), serverWire, time.Now())
				if err != nil || !receipt.Granted() {
					t.Fatal("no signed WAN retry", err)
				}
				info, _, _, err := recordIntroduction(serverWire, time.Now())
				if err != nil {
					t.Fatal(err)
				}
				err = a.introduceWithRecord(t.Context(), a.scope, info, false, serverWire, receipt)
				if !consent {
					if err == nil || len(b.Peers()) != 0 {
						t.Fatal("saved records opened incoming WAN exposure without session permission", err)
					}
					return
				}
				if err != nil {
					t.Fatal("explicitly allowed signed WAN introduction failed", err)
				}
				// Expiring displayed readiness must not prohibit an authenticated
				// attempt on the still-live source-bound connection. No dial is
				// needed; the actual recipient commit/ACK supplies fresh evidence.
				a.scope.mu.Lock()
				old := time.Now().Add(-2 * peerFreshness)
				for key, value := range a.scope.peers {
					value.LastSeen = old
					a.scope.peers[key] = value
				}
				for key, value := range a.scope.observed {
					value.LastSeen = old
					a.scope.observed[key] = value
				}
				a.scope.mu.Unlock()
				if len(a.Peers()) != 0 {
					t.Fatal("expired readiness remained visible")
				}
				if err := a.SendVia(t.Context(), "internet", b.opts.Identity.NostrPublicKey().Hex(), []byte("guarded WAN payload")); err != nil {
					t.Fatal(err)
				}
				select {
				case payload := <-received:
					if payload != "guarded WAN payload" {
						t.Fatal(payload)
					}
				case <-time.After(time.Second):
					t.Fatal("no recipient acknowledgement")
				}
				for _, budget := range traffic {
					if snapshot := budget.Snapshot(); snapshot.PayloadBytes <= 0 || snapshot.PayloadBytes+snapshot.PendingBytes > snapshot.LimitBytes {
						t.Fatal("encrypted WAN socket traffic escaped shared accounting", snapshot)
					}
				}
				if budget, err := books[0].WANBudget(t.Context(), time.Now()); err != nil || budget.AdmittedHour != 1 {
					t.Fatal("actual peer socket did not charge its signed destination", budget, err)
				}
				beforeRefresh := a.DialSnapshot().Counts
				a.scope.mu.Lock()
				for key, value := range a.scope.peers {
					value.LastSeen = old
					a.scope.peers[key] = value
				}
				for key, value := range a.scope.observed {
					value.LastSeen = old
					a.scope.observed[key] = value
				}
				a.scope.mu.Unlock()
				if len(a.Peers()) != 0 {
					t.Fatal("expired evidence stayed visible before a fresh response")
				}
				connections := a.scope.h.Network().ConnsToPeer(b.opts.Identity.PeerID())
				if len(connections) != 1 {
					t.Fatal("missing source-bound native connection")
				}
				if protocol == "tcp" && tcpreuse.ReuseportIsAvailable() {
					owned, _, _, err := recordIntroduction(clientWire, time.Now())
					if err != nil || len(owned.Addrs) != 1 || !connections[0].LocalMultiaddr().Equal(owned.Addrs[0]) {
						t.Fatal("guarded WAN TCP did not use its actual owned listening endpoint", connections[0].LocalMultiaddr(), owned.Addrs, err)
					}
				}
				if err := a.refreshPeerEvidence(t.Context(), a.scope, connections[0]); err != nil {
					t.Fatal("existing WAN connection could not refresh authenticated evidence", err)
				}
				if got := a.DialSnapshot(); got.Counts != beforeRefresh || got.InternetPeers != 1 {
					t.Fatal("evidence refresh dialled or lost the connection family", got)
				}
				for _, service := range []*Service{a, b} {
					if got := service.opts.Connections.Snapshot(); got.PeerInternet != 1 || got.Internet != 0 {
						t.Fatal("native wider-network connection has no owned family", got)
					}
					if got := service.DialSnapshot(); got.InternetPeers != 1 || got.LANPeers != 0 {
						t.Fatal("Internet stream appeared as LAN evidence", got)
					}
				}
				// Keep a real LAN connection while the Internet family retires.
				c := loopbackService(t, protocol, func(context.Context, string, []byte) error { return nil })
				startTestService(t, c)
				if err := a.ConnectLAN(t.Context(), c.opts.Identity.PeerID().String(), c.Addresses()); err != nil {
					t.Fatal(err)
				}
				allowWAN[0].Store(false)
				allowWAN[1].Store(false)
				a.RefreshPolicy()
				b.RefreshPolicy()
				deadline := time.Now().Add(time.Second)
				for a.opts.Connections.Snapshot().PeerInternet != 0 || b.opts.Connections.Snapshot().PeerInternet != 0 {
					if time.Now().After(deadline) {
						t.Fatal("policy refresh did not join local wider-network scopes", a.opts.Connections.Snapshot(), b.opts.Connections.Snapshot())
					}
					time.Sleep(time.Millisecond)
				}
				if got := a.DialSnapshot(); got.InternetPeers != 0 || got.LANPeers != 1 {
					t.Fatal("family retirement corrupted current evidence", got)
				}
				if err := a.SendVia(t.Context(), "beacon", c.opts.Identity.NostrPublicKey().Hex(), []byte("LAN remains reachable")); err != nil {
					t.Fatal(err)
				}
				if err := a.SendVia(t.Context(), "internet", b.opts.Identity.NostrPublicKey().Hex(), []byte("must remain queued")); err == nil {
					t.Fatal("retired Internet family accepted another payload")
				}
			})
		}
	}
}

func TestPendingWANHandshakesShareAdmissionAndJoinOnShutdown(t *testing.T) {
	ip := localOffLinkIPv4(t).String()
	var received atomic.Int32
	server := loopbackService(t, "tcp", func(context.Context, string, []byte) error {
		received.Add(1)
		return nil
	})
	contact := loopbackService(t, "tcp", nil)
	book, err := addressbook.Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), server.opts.Identity)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = book.Close() })
	server.opts.Records = &incomingBookFixture{Book: book, allowed: contact.opts.Identity.NostrPublicKey().Hex()}
	server.opts.AllowWAN = func() bool { return true }
	// Model two independently owned WSS handshakes using the same root budgets.
	// Links must retain their ownership while admitting only the remaining two.
	for range 2 {
		release, ok := server.opts.Connections.Acquire(policy.InternetConnection)
		if !ok {
			t.Fatal("external connection admission failed")
		}
		defer release()
		finish, ok := server.opts.Traffic.BeginHandshake()
		if !ok {
			t.Fatal("external handshake admission failed")
		}
		defer finish()
	}
	cancel, done := startTestService(t, server)
	address := ma.StringCast(listenWANTestAddress(t, server, "tcp", ip))
	port, err := address.ValueForProtocol(ma.P_TCP)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	wire := routeRecord(t, contact, []string{fmt.Sprintf("/ip4/%s/tcp/1/p2p/%s", ip, contact.opts.Identity.PeerID())}, now)
	if _, err := book.Import(t.Context(), wire, now); err != nil {
		t.Fatal(err)
	}
	if err := server.refreshIngress(t.Context(), server.scope, [][]byte{wire}, now); err != nil {
		t.Fatal(err)
	}
	scope := server.scope
	dialer := net.Dialer{Timeout: time.Second, LocalAddr: &net.TCPAddr{IP: net.ParseIP(ip)}}
	for range 8 {
		conn, err := dialer.DialContext(t.Context(), "tcp4", net.JoinHostPort(ip, port))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close() }()
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		scope.gater.mu.Lock()
		pending := len(scope.gater.acceptedTCP)
		scope.gater.mu.Unlock()
		traffic := server.opts.Traffic.Snapshot()
		connections := server.opts.Connections.Snapshot()
		if pending > 2 || traffic.StartingConnections > 4 || connections.Total > MaxConnections {
			t.Fatal("incomplete handshakes escaped shared admission", pending, traffic, connections)
		}
		if pending == 2 && traffic.StartingConnections == 4 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("native incomplete handshakes were not exercised", pending, traffic, connections)
		}
		time.Sleep(time.Millisecond)
	}
	if received.Load() != 0 || len(server.Peers()) != 0 {
		t.Fatal("incomplete cryptographic handshakes became delivery evidence")
	}
	// Leave all remote sockets open: only owned cancellation may unblock the
	// native read and settle its pending byte ticket before Run returns.
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("pending native handshakes prevented shutdown")
	}
	if got := server.opts.Connections.Snapshot(); got.Total != 2 || got.Internet != 2 || got.PeerInternet != 0 {
		t.Fatal("Links leaked admission or released another owner's socket", got)
	}
	if got := server.opts.Traffic.Snapshot(); got.StartingConnections != 2 || got.PendingBytes != 0 {
		t.Fatal("pending native traffic did not settle before shutdown", got)
	}
	scope.gater.mu.Lock()
	defer scope.gater.mu.Unlock()
	if len(scope.gater.acceptedTCP) != 0 {
		t.Fatal("accepted handshake registry retained retired sockets")
	}
}
