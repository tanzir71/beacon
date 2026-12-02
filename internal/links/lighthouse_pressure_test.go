package links

import (
	"context"
	"fmt"
	"net"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
	"github.com/tanzir71/beacon/internal/links/policy"
)

type receptionBookFixture struct {
	*incomingBookFixture
	choice atomic.Bool
}

func (b *receptionBookFixture) IncomingAllowed(public string) bool {
	return b.choice.Load() && public == b.allowed
}

func TestSignedOutgoingDirectoryConnectionDoesNotGrantPrivateReception(t *testing.T) {
	ip := localOffLinkIPv4(t).String()
	for _, protocol := range []string{"tcp", "quic-v1"} {
		t.Run(protocol, func(t *testing.T) {
			var received atomic.Int32
			a := loopbackService(t, protocol, nil)
			b := loopbackService(t, protocol, func(context.Context, string, []byte) error { received.Add(1); return nil })
			books := make([]*receptionBookFixture, 2)
			for index, service := range []*Service{a, b} {
				book, err := addressbook.Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), service.opts.Identity)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = book.Close() })
				other := a
				if index == 0 {
					other = b
				}
				books[index] = &receptionBookFixture{incomingBookFixture: &incomingBookFixture{Book: book, allowed: other.opts.Identity.NostrPublicKey().Hex()}}
				service.opts.Records = books[index]
				service.opts.AllowWAN = func() bool { return true }
				service.opts.AllowOutbound = func() bool { return false }
				startTestService(t, service)
			}
			books[0].choice.Store(true)
			now := time.Now()
			aWire := routeRecord(t, a, []string{listenWANTestAddress(t, a, protocol, ip)}, now)
			bWire := routeRecord(t, b, []string{listenWANTestAddress(t, b, protocol, ip)}, now)
			if _, err := books[0].Import(t.Context(), bWire, now); err != nil {
				t.Fatal(err)
			}
			if err := a.refreshIngress(t.Context(), a.scope, [][]byte{bWire}, now); err != nil {
				t.Fatal(err)
			}
			if _, err := books[1].Import(t.Context(), aWire, now); err != nil {
				t.Fatal(err)
			}
			receipt, err := books[1].ReserveDial(t.Context(), aWire, now)
			if err != nil || !receipt.Granted() {
				t.Fatal("missing actual source reservation", err)
			}
			info, _, _, err := recordIntroduction(aWire, now)
			if err != nil {
				t.Fatal(err)
			}
			if err := b.introduceWithRecord(t.Context(), b.scope, info, false, aWire, receipt); err != nil {
				t.Fatal(err)
			}
			if err := a.SendVia(t.Context(), "internet", b.opts.Identity.NostrPublicKey().Hex(), []byte("directory knowledge is not a private-message choice")); err == nil || received.Load() != 0 {
				t.Fatal("automatic outgoing record connection granted private reception", err)
			}
			books[1].choice.Store(true)
			if err := a.SendVia(t.Context(), "internet", b.opts.Identity.NostrPublicKey().Hex(), []byte("explicit current-session contact choice")); err != nil || received.Load() != 1 {
				t.Fatal("current-session choice could not use existing authenticated source", err, received.Load())
			}
		})
	}
}

func TestPublicRendezvousPendingHandshakesRetireWithExactPermission(t *testing.T) {
	ip := localOffLinkIPv4(t).String()
	permission := lighthouse.NewSession()
	t.Cleanup(permission.Close)
	if err := permission.Enable(t.Context(), lighthouse.Rendezvous, true); err != nil {
		t.Fatal(err)
	}
	server := loopbackService(t, "tcp", nil)
	book, err := addressbook.Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), server.opts.Identity)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = book.Close() })
	server.opts.Records = book // No accepted contact or incoming source exists.
	server.opts.AllowWAN = func() bool { return true }
	server.opts.AllowOutbound = func() bool { return false }
	server.opts.Lighthouse = permission
	for range 2 {
		release, ok := server.opts.Connections.Acquire(policy.InternetConnection)
		if !ok {
			t.Fatal("external connection admission failed")
		}
		t.Cleanup(release)
		finish, ok := server.opts.Traffic.BeginHandshake()
		if !ok {
			t.Fatal("external handshake admission failed")
		}
		t.Cleanup(finish)
	}
	cancel, done := startTestService(t, server)
	address := ma.StringCast(listenWANTestAddress(t, server, "tcp", ip))
	port, err := address.ValueForProtocol(ma.P_TCP)
	if err != nil {
		t.Fatal(err)
	}
	scope := server.scope
	dialer := net.Dialer{Timeout: time.Second, LocalAddr: &net.TCPAddr{IP: net.ParseIP(ip)}}
	for range 8 {
		conn, err := dialer.DialContext(t.Context(), "tcp4", net.JoinHostPort(ip, port))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
	}
	wait := func(label string, check func(int, policy.TrafficSnapshot) bool) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for {
			scope.gater.mu.Lock()
			pending := len(scope.gater.acceptedTCP)
			scope.gater.mu.Unlock()
			traffic := server.opts.Traffic.Snapshot()
			if pending > 2 || traffic.StartingConnections > 4 || server.opts.Connections.Snapshot().Total > policy.LighthouseConnections {
				t.Fatal("anonymous handshakes escaped shared admission", pending, traffic)
			}
			if check(pending, traffic) {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal(label, pending, traffic)
			}
			time.Sleep(time.Millisecond)
		}
	}
	wait("native public pending handshakes were not exercised", func(pending int, traffic policy.TrafficSnapshot) bool {
		return pending == 2 && traffic.StartingConnections == 4 && traffic.PendingBytes > 0
	})
	if len(server.Peers()) != 0 || server.RecordSnapshot().Imported != 0 {
		t.Fatal("unfinished cryptographic handshakes became authenticated evidence")
	}
	if err := permission.Disable(t.Context()); err != nil {
		t.Fatal(err)
	}
	// Remote sockets remain open and Run remains live. Only exact permission
	// cancellation can interrupt native reads and settle their byte tickets.
	wait("revoked permission retained anonymous sockets", func(pending int, traffic policy.TrafficSnapshot) bool {
		return pending == 0 && traffic.StartingConnections == 2 && traffic.PendingBytes == 0
	})
	if !server.Ready() || server.opts.Connections.Limit() != policy.LighthouseConnections {
		t.Fatal("revocation lost Run ownership before cleanup joined")
	}
	if err := permission.Enable(t.Context(), lighthouse.Rendezvous, true); err != nil {
		t.Fatal(err)
	}
	if scope.gater.publicRendezvous() || server.LighthouseSnapshot().Active {
		t.Fatal("later permission revived an old native scope")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("public pending cleanup did not join")
	}
	if got := server.opts.Connections.Snapshot(); got.Total != 2 || got.Internet != 2 || got.PeerInternet != 0 || server.opts.Connections.Limit() != policy.MaxConnections {
		t.Fatal("cleanup leaked admission or released another owner's sockets", got)
	}
}

func TestLighthouseSDKProfileShares512SlotsAndRetainsStreamMemoryLimits(t *testing.T) {
	base, err := newResourceManagerForConnections(policy.LighthouseConnections)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = base.Close() })
	permission := lighthouse.NewSession()
	t.Cleanup(permission.Close)
	if err := permission.Enable(t.Context(), lighthouse.Rendezvous, true); err != nil {
		t.Fatal(err)
	}
	budget := policy.NewConnectionBudget()
	releaseProfile, ok := budget.AcquireLighthouse(permission.Capture().Context)
	if !ok {
		t.Fatal("profile not acquired")
	}
	t.Cleanup(releaseProfile)
	rm := shareConnectionBudget(base, budget)
	for range 4 {
		release, ok := budget.Acquire(policy.InternetConnection)
		if !ok {
			t.Fatal("WSS owner not admitted")
		}
		t.Cleanup(release)
	}
	for range policy.LighthouseConnections - 4 {
		scope, err := rm.OpenConnection(network.DirInbound, true, ma.StringCast("/ip4/127.0.0.1/tcp/1"))
		if err != nil {
			t.Fatal("declared SDK profile rejected an available slot", err)
		}
		t.Cleanup(scope.Done)
	}
	if scope, err := rm.OpenConnection(network.DirOutbound, true, ma.StringCast("/ip4/127.0.0.1/tcp/1")); err == nil {
		scope.Done()
		t.Fatal("SDK profile bypassed the shared 512-slot ceiling")
	}
	var first network.StreamManagementScope
	for i := range maxStreams {
		stream, err := rm.OpenStream(peer.ID(fmt.Sprintf("lighthouse-resource-peer-%d", i/8)), network.DirInbound)
		if err != nil {
			t.Fatal("available stream refused", i, err)
		}
		t.Cleanup(stream.Done)
		if i == 0 {
			first = stream
		}
	}
	if stream, err := rm.OpenStream(peer.ID("lighthouse-extra-peer"), network.DirOutbound); err == nil {
		stream.Done()
		t.Fatal("lighthouse profile enlarged the 64-stream ceiling")
	}
	if err := first.ReserveMemory(33<<20, network.ReservationPriorityAlways); err == nil {
		first.ReleaseMemory(33 << 20)
		t.Fatal("lighthouse profile enlarged the 32 MiB memory ceiling")
	}
	if err := permission.Disable(t.Context()); err != nil {
		t.Fatal(err)
	}
	if scope, err := rm.OpenConnection(network.DirInbound, true, ma.StringCast("/ip4/127.0.0.1/tcp/1")); err == nil {
		scope.Done()
		t.Fatal("revoked profile admitted more sockets while old scopes drained")
	}
}
