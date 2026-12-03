package links

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"path/filepath"
	"testing"
	"time"

	libp2p "github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/client"
	"github.com/libp2p/go-libp2p/p2p/protocol/holepunch"
	"github.com/libp2p/go-libp2p/p2p/protocol/identify"
	quic "github.com/libp2p/go-libp2p/p2p/transport/quic"
	"github.com/libp2p/go-libp2p/p2p/transport/tcp"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
)

// Isolate standard DCUtR from background record routing. The adapter still has
// to obtain a real due receipt from the actual encrypted book before any dial.
type holePunchSmokeBook struct{ *addressbook.Book }

func (*holePunchSmokeBook) IncomingAllowed(string) bool { return true }
func (b *holePunchSmokeBook) ReserveDial(ctx context.Context, wire []byte, now time.Time) (*addressbook.DialReservation, error) {
	if _, ok := ctx.Value(holePunchAttemptKey{}).(*holePunchAttempt); !ok {
		return nil, nil
	}
	return b.Book.ReserveDial(ctx, wire, now)
}

func TestGuardedHolePunchQUICSmoke(t *testing.T) {
	guardedHolePunchSmoke(t, "quic-v1")
}

func TestGuardedHolePunchTCPSmoke(t *testing.T) {
	guardedHolePunchSmoke(t, "tcp")
}

func TestCautiousHolePunchRefusesBeforeAdmission(t *testing.T) {
	g := &lanGater{allowOutbound: func() bool { return false }, allowWAN: func() bool { return false }, allowMailbox: func() bool { return true }}
	p := &holePunchScope{r: &serviceScope{ctx: t.Context(), gater: g}}
	if p.allowed() {
		t.Fatal("cautious mailbox permission enabled direct upgrades")
	}
	if attempt, err := p.begin(nil); attempt != nil || err == nil || len(p.attempts) != 0 {
		t.Fatal("cautious mode reached direct admission", attempt, err)
	}
}

func guardedHolePunchSmoke(t *testing.T, transport string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	server := loopbackService(t, "tcp", nil)
	permission := lighthouse.NewSession()
	t.Cleanup(permission.Close)
	if err := permission.Enable(ctx, lighthouse.Relay, true); err != nil {
		t.Fatal(err)
	}
	server.opts.Lighthouse = permission
	server.opts.AllowWAN = func() bool { return true }
	serverBook, err := addressbook.Open(ctx, filepath.Join(t.TempDir(), "relay.db"), server.opts.Identity)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = serverBook.Close() })
	server.opts.Records = &relaySmokeBook{Book: serverBook}
	startTestService(t, server)
	b := loopbackService(t, transport, nil)
	b.opts.AllowWAN = func() bool { return true }
	b.holePunchPrivateForTest, b.holePunchImmediateForTest = true, true
	book, err := addressbook.Open(ctx, filepath.Join(t.TempDir(), "client.db"), b.opts.Identity)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = book.Close() })
	b.opts.Records = &holePunchSmokeBook{Book: book}
	startTestService(t, b)
	relayWire, err := server.LocalRecord(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := book.Import(ctx, relayWire, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := b.ConnectLAN(ctx, server.scope.localID.String(), server.Addresses()); err != nil {
		t.Fatal(err)
	}
	identity := testIdentity(t)
	listen := "/ip4/127.0.0.1/udp/0/quic-v1"
	if transport == "tcp" {
		listen = "/ip4/127.0.0.1/tcp/0"
	}
	a, err := libp2p.New(libp2p.Identity(identity.Libp2pPrivateKey()), libp2p.NoTransports,
		libp2p.Transport(tcp.NewTCPTransport), libp2p.Transport(quic.NewTransport),
		libp2p.ListenAddrStrings(listen), libp2p.DisableIdentifyAddressDiscovery(),
		libp2p.ForceReachabilityPrivate(), libp2p.Ping(false), libp2p.DisableMetrics())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	relayInfo := peer.AddrInfo{ID: server.scope.localID, Addrs: server.scope.h.Addrs()}
	if _, err := client.Reserve(ctx, a, relayInfo); err != nil {
		t.Fatal(err)
	}
	bogus, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bogus.Close() })
	unsigned, err := ma.NewMultiaddr("/ip4/127.0.0.1/udp/" + portString(bogus.LocalAddr()) + "/quic-v1")
	if err != nil {
		t.Fatal(err)
	}
	standard, err := holepunch.NewService(a, a.(interface{ IDService() identify.IDService }).IDService(), func() []ma.Multiaddr {
		return append([]ma.Multiaddr{unsigned, ma.StringCast("/dns4/never-resolve.invalid/udp/4001/quic-v1")}, a.Addrs()...)
	}, holepunch.DirectDialTimeout(connectionDialTimeout))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = standard.Close() })
	type arrival struct {
		data    []byte
		limited bool
	}
	received := make(chan arrival, 1)
	a.SetStreamHandler(deliveryProtocol, func(stream network.Stream) {
		defer func() { _ = stream.Close() }()
		_ = stream.SetDeadline(time.Now().Add(requestTimeout))
		var header [5]byte
		if _, err := io.ReadFull(stream, header[:]); err != nil {
			return
		}
		length := binary.BigEndian.Uint32(header[1:])
		if length > MaxPayload {
			_ = stream.Reset()
			return
		}
		if length > 0 {
			data := make([]byte, int(length))
			if _, err := io.ReadFull(stream, data); err != nil {
				return
			}
			received <- arrival{data: data, limited: stream.Conn().Stat().Limited}
		}
		_, _ = stream.Write([]byte{1})
	})
	now := time.Now()
	aRelay := relayInfo.Addrs[0].String() + "/p2p/" + relayInfo.ID.String() + "/p2p-circuit/p2p/" + a.ID().String()
	aWire, err := addressbook.Sign(ctx, identity, addressbook.Record{PublicKey: identity.NostrPublicKey().Hex(), PeerID: a.ID().String(),
		Addresses: []string{a.Addrs()[0].String() + "/p2p/" + a.ID().String(), aRelay}, Roles: []string{}, IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix()}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := book.Import(ctx, aWire, now); err != nil {
		t.Fatal(err)
	}
	if err := b.refreshIngress(ctx, b.scope, [][]byte{aWire}, now); err != nil {
		t.Fatal(err)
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
	wait("guarded reservation and standard protocol handler", func() bool {
		return b.scope.relayClient.publicationCandidate() != nil && b.scope.holePunch.ready.Load()
	})
	through := b.scope.relayClient.publicationCandidate()
	if err := a.Connect(ctx, peer.AddrInfo{ID: b.scope.localID, Addrs: []ma.Multiaddr{through}}); err != nil {
		t.Fatal("standard peer could not establish the coordination circuit", err)
	}
	if conns := a.Network().ConnsToPeer(b.scope.localID); len(conns) != 1 || !conns[0].Stat().Limited {
		t.Fatal("smoke bypassed the initial circuit")
	}
	wait("authenticated standard "+transport+" upgrade", func() bool {
		p := b.scope.holePunch
		p.mu.Lock()
		success := p.succeeded == 1
		p.mu.Unlock()
		return success && hasDirectPeerConnection(b.scope.h, a.ID())
	})
	status := b.LighthouseSnapshot()
	if !status.Valid() || !status.ConnectionUpgrades.Available || status.ConnectionUpgrades.Attempts != 1 || status.ConnectionUpgrades.Successful != 1 || status.Active {
		t.Fatal("standard upgrade was confused with public serving or unbounded status", status)
	}
	payload := []byte("opaque application packet after standard DCUtR")
	if err := b.SendVia(ctx, "beacon", identity.NostrPublicKey().Hex(), payload); err != nil {
		t.Fatal("upgraded application delivery/ACK", err)
	}
	select {
	case actual := <-received:
		if actual.limited || !bytes.Equal(actual.data, payload) {
			t.Fatal("application failed to select the authenticated direct upgrade", actual)
		}
	case <-ctx.Done():
		t.Fatal("upgraded payload missing")
	}
	_ = bogus.SetReadDeadline(time.Now().Add(time.Millisecond))
	var packet [2048]byte
	if n, _, err := bogus.ReadFromUDP(packet[:]); err == nil || n != 0 {
		t.Fatal("unsigned observed address caused network I/O", n, err)
	}
	retry, err := book.ReserveDial(ctx, aWire, time.Now())
	if err != nil || retry == nil || retry.Granted() || !retry.NextAttempt().After(time.Now()) {
		t.Fatal("hole punching bypassed the actual persisted retry", retry, err)
	}
}

func portString(address net.Addr) string {
	_, port, _ := net.SplitHostPort(address.String())
	return port
}
