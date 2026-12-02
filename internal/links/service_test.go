package links

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/transport"
	rcmgr "github.com/libp2p/go-libp2p/p2p/host/resource-manager"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/identity"
)

func testIdentity(t *testing.T) *identity.Identity {
	t.Helper()
	id, err := identity.Open(filepath.Join(t.TempDir(), "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func loopbackService(t *testing.T, transport string, receive func(context.Context, string, []byte) error) *Service {
	t.Helper()
	s := NewService(Options{Identity: testIdentity(t), DisplayName: "not broadcast", Receive: receive})
	address := "/ip4/127.0.0.1/tcp/0"
	if transport == "quic-v1" {
		address = "/ip4/127.0.0.1/udp/0/quic-v1"
	}
	s.listenForTest = []ma.Multiaddr{ma.StringCast(address)}
	s.disableMDNSForTest = true
	return s
}

func startTestService(t *testing.T, s *Service) (context.CancelFunc, <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx); close(done) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("Run did not join on cancellation")
		}
	})
	deadline := time.Now().Add(5 * time.Second)
	for !s.Ready() && time.Now().Before(deadline) {
		select {
		case err := <-done:
			t.Fatal("Run exited before ready", err)
		default:
		}
		time.Sleep(time.Millisecond)
	}
	if !s.Ready() {
		t.Fatal("service did not become ready")
	}
	return cancel, done
}

func introduceTestPeer(t *testing.T, a, b *Service) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.ConnectLAN(ctx, b.opts.Identity.PeerID().String(), b.Addresses()); err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]*Service{{a, b}, {b, a}} {
		peers := pair[0].Peers()
		if len(peers) != 1 || peers[0].PeerID != pair[1].opts.Identity.PeerID().String() || peers[0].NostrPublicKey != pair[1].opts.Identity.NostrPublicKey().Hex() || peers[0].Evidence != "authenticated-lan-stream" {
			t.Fatalf("unauthenticated/missing peer evidence: %+v", peers)
		}
		if peers[0].DisplayName != peers[0].PeerID {
			t.Fatal("unverified name published")
		}
	}
}

func signedTestPayload(t *testing.T, id *identity.Identity) []byte {
	t.Helper()
	event := nostr.Event{Kind: 1, CreatedAt: nostr.Now(), Content: "opaque signed test event"}
	if err := id.Signer().SignEvent(context.Background(), &event); err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

func TestServiceDoesNotStartBeforeRun(t *testing.T) {
	s := NewService(Options{Identity: testIdentity(t)})
	if s.Ready() || len(s.Peers()) != 0 || len(s.Addresses()) != 0 {
		t.Fatal("constructor started service")
	}
	if !errors.Is(s.Send(context.Background(), "", nil), ErrNotRunning) {
		t.Fatal("send before Run")
	}
	if !errors.Is(s.ConnectLAN(context.Background(), "", nil), ErrNotRunning) {
		t.Fatal("connect before Run")
	}
	if err := NewService(Options{}).Run(context.Background()); err == nil {
		t.Fatal("missing identity accepted")
	}
}

func TestLANServicesAuthenticatedDeliveryACK(t *testing.T) {
	for _, transport := range []string{"quic-v1", "tcp"} {
		t.Run(transport, func(t *testing.T) {
			entered := make(chan string, 1)
			persist := make(chan struct{})
			reply := make(chan []byte, 1)
			a := loopbackService(t, transport, func(_ context.Context, _ string, payload []byte) error {
				reply <- append([]byte(nil), payload...)
				return nil
			})
			b := loopbackService(t, transport, func(ctx context.Context, sender string, payload []byte) error {
				var event nostr.Event
				if err := json.Unmarshal(payload, &event); err != nil || !event.VerifySignature() {
					return ErrRejected
				}
				entered <- sender
				select {
				case <-persist:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			})
			startTestService(t, a)
			startTestService(t, b)
			introduceTestPeer(t, a, b)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			payload := signedTestPayload(t, a.opts.Identity)
			sent := make(chan error, 1)
			go func() { sent <- a.Send(ctx, b.opts.Identity.NostrPublicKey().Hex(), payload) }()
			select {
			case sender := <-entered:
				if sender != a.opts.Identity.NostrPublicKey().Hex() {
					t.Fatal("wrong authenticated sender", sender)
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			select {
			case err := <-sent:
				t.Fatal("ACK before persistence", err)
			default:
			}
			close(persist)
			if err := <-sent; err != nil {
				t.Fatal(err)
			}
			if err := b.Send(ctx, a.opts.Identity.NostrPublicKey().Hex(), payload); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(<-reply, payload) {
				t.Fatal("payload changed")
			}
			conn := a.scope.h.Network().ConnsToPeer(b.opts.Identity.PeerID())[0]
			state := conn.ConnState()
			if state.Transport != transport || (transport == "tcp" && string(state.Security) != "/noise") {
				t.Fatalf("unexpected transport/security: %+v", state)
			}
			t.Logf("%s authenticated peer IDs and reciprocal signed-event payloads; ACK waited for callback", transport)
		})
	}
}

func TestExplicitIntroductionReplacesSupersededListener(t *testing.T) {
	var oldReceives, newReceives atomic.Int32
	a := loopbackService(t, "tcp", nil)
	old := loopbackService(t, "tcp", func(context.Context, string, []byte) error {
		oldReceives.Add(1)
		return nil
	})
	startTestService(t, a)
	startTestService(t, old)
	introduceTestPeer(t, a, old)
	connection := a.scope.h.Network().ConnsToPeer(old.opts.Identity.PeerID())[0]
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := a.ConnectLAN(ctx, old.opts.Identity.PeerID().String(), old.Addresses()); err != nil {
		t.Fatal(err)
	}
	if connection.IsClosed() {
		t.Fatal("unchanged listener introduction closed its healthy connection")
	}
	// Keep the old transport alive to model delayed disconnect observation. The
	// installation identity is stable, while its replacement has a new listener.
	replacement := NewService(Options{Identity: old.opts.Identity, Receive: func(context.Context, string, []byte) error {
		newReceives.Add(1)
		return nil
	}})
	replacement.listenForTest = []ma.Multiaddr{ma.StringCast("/ip4/127.0.0.1/tcp/0")}
	replacement.disableMDNSForTest = true
	startTestService(t, replacement)
	if err := a.ConnectLAN(ctx, replacement.opts.Identity.PeerID().String(), replacement.Addresses()); err != nil {
		t.Fatal(err)
	}
	if !connection.IsClosed() || len(replacement.Peers()) != 1 {
		t.Fatal("fresh introduction authenticated the superseded listener instead of its replacement")
	}
	if err := a.Send(ctx, replacement.opts.Identity.NostrPublicKey().Hex(), signedTestPayload(t, a.opts.Identity)); err != nil {
		t.Fatal(err)
	}
	if oldReceives.Load() != 0 || newReceives.Load() != 1 {
		t.Fatalf("delivery used the superseded listener: old=%d new=%d", oldReceives.Load(), newReceives.Load())
	}
}

func TestFreshIntroductionCancelsAndJoinsStaleDiscovery(t *testing.T) {
	a, b := loopbackService(t, "tcp", nil), loopbackService(t, "tcp", nil)
	startTestService(t, a)
	startTestService(t, b)
	var streams atomic.Int32
	entered := make(chan struct{})
	b.scope.h.SetStreamHandler(deliveryProtocol, func(stream network.Stream) {
		if !b.scope.admit() {
			_ = stream.Reset()
			return
		}
		defer b.scope.release()
		if streams.Add(1) != 1 {
			b.receive(b.scope, stream)
			return
		}
		defer func() { _ = stream.Close() }()
		var header [5]byte
		if _, err := io.ReadFull(stream, header[:]); err != nil {
			return
		}
		close(entered)
		_, _ = io.Copy(io.Discard, stream)
	})
	info, err := peer.AddrInfoFromP2pAddr(ma.StringCast(b.Addresses()[0]))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	stale := make(chan error, 1)
	go func() { stale <- a.introduce(ctx, a.scope, *info, false) }()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("discovery did not reach the stalled handshake")
	}
	if err := a.ConnectLAN(ctx, b.opts.Identity.PeerID().String(), b.Addresses()); err != nil {
		t.Fatal("fresh introduction did not supersede discovery", err)
	}
	select {
	case err := <-stale:
		if err == nil {
			t.Fatal("unacknowledged discovery reported success")
		}
	case <-time.After(100 * time.Millisecond):
		t.Fatal("fresh introduction left stale discovery running")
	}
	if len(a.Peers()) != 1 || len(b.Peers()) != 1 {
		t.Fatal("fresh introduction lost reciprocal authenticated evidence")
	}
}

type stalledConnectHost struct {
	host.Host
	entered chan struct{}
}

func (wrapper stalledConnectHost) Connect(ctx context.Context, _ peer.AddrInfo) error {
	select {
	case wrapper.entered <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return ctx.Err()
}

func TestIntroductionUsesArrivingAuthenticatedConnection(t *testing.T) {
	a, b := loopbackService(t, "tcp", nil), loopbackService(t, "tcp", nil)
	startTestService(t, a)
	startTestService(t, b)
	entered := make(chan struct{}, 1)
	a.scope.h = stalledConnectHost{Host: a.scope.h, entered: entered}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- a.ConnectLAN(ctx, b.opts.Identity.PeerID().String(), b.Addresses()) }()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("outgoing connection did not stall")
	}
	if err := b.ConnectLAN(ctx, a.opts.Identity.PeerID().String(), a.Addresses()); err != nil {
		t.Fatal("reciprocal introduction", err)
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatal("pending introduction ignored the authenticated incoming connection", err)
		}
	case <-ctx.Done():
		t.Fatal("pending dial blocked an authenticated incoming connection")
	}
	if len(a.Peers()) != 1 || len(b.Peers()) != 1 {
		t.Fatal("arriving connection did not establish reciprocal evidence")
	}
}

type connectionTrace func(rcmgr.TraceEvt)

func (trace connectionTrace) ConsumeEvent(event rcmgr.TraceEvt) { trace(event) }

func TestNormalMDNSHostsExplicitIntroductionAndRestart(t *testing.T) {
	a := NewService(Options{Identity: testIdentity(t), Receive: func(context.Context, string, []byte) error { return nil }})
	b := NewService(Options{Identity: testIdentity(t), Receive: func(context.Context, string, []byte) error { return nil }})
	for label, service := range map[string]*Service{"a": a, "b": b} {
		service.resourceTraceForTest = connectionTrace(func(event rcmgr.TraceEvt) {
			if strings.HasPrefix(event.Name, "peer:") && (event.Type == rcmgr.TraceAddConnEvt || event.Type == rcmgr.TraceRemoveConnEvt || event.Type == rcmgr.TraceBlockAddConnEvt) {
				t.Logf("%s %s %s inbound=%d outbound=%d deltaIn=%d deltaOut=%d", label, event.Type, event.Name, event.ConnsIn, event.ConnsOut, event.DeltaIn, event.DeltaOut)
			}
		})
	}
	startTestService(t, a)
	stopB, doneB := startTestService(t, b)
	connect := func() {
		t.Helper()
		r := a.scope
		r.gater.mu.Lock()
		before := r.gater.allowedDials
		r.gater.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := a.ConnectLAN(ctx, b.opts.Identity.PeerID().String(), b.Addresses()); err != nil {
			r.gater.mu.Lock()
			defer r.gater.mu.Unlock()
			t.Fatalf("normal mDNS introduction: preexisting allowed gates=%d, after allowed=%d denied=%d, connected=%d: %v", before, r.gater.allowedDials, r.gater.deniedDials, len(r.h.Network().Conns()), err)
		}
		// Real multicast may also introduce other local test processes or Beacon
		// installations. Require the intended authenticated identity in each
		// direction rather than assuming exclusive ownership of the LAN.
		for _, pair := range [][2]*Service{{a, b}, {b, a}} {
			found := false
			for _, known := range pair[0].Peers() {
				if known.PeerID == pair[1].opts.Identity.PeerID().String() && known.NostrPublicKey == pair[1].opts.Identity.NostrPublicKey().Hex() && known.Evidence == "authenticated-lan-stream" {
					found = true
				}
			}
			if !found {
				t.Fatalf("normal introduction did not authenticate %s: %+v", pair[1].opts.Identity.PeerID(), pair[0].Peers())
			}
		}
		if err := a.Send(ctx, b.opts.Identity.NostrPublicKey().Hex(), signedTestPayload(t, a.opts.Identity)); err != nil {
			t.Fatal(err)
		}
		if err := b.Send(ctx, a.opts.Identity.NostrPublicKey().Hex(), signedTestPayload(t, b.opts.Identity)); err != nil {
			t.Fatal(err)
		}
	}
	connect()
	stopB()
	select {
	case err := <-doneB:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("normal mDNS host did not stop")
	}
	startTestService(t, b)
	connect()
}

func TestLANRejectsWrongPeerAndOversizedFrames(t *testing.T) {
	var received atomic.Int32
	a := loopbackService(t, "tcp", nil)
	b := loopbackService(t, "tcp", func(context.Context, string, []byte) error { received.Add(1); return nil })
	startTestService(t, a)
	startTestService(t, b)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	wrong := testIdentity(t)
	// Bare addresses force a real expected-peer authentication failure, rather
	// than just a mismatched /p2p suffix validation failure.
	var bare []string
	for _, addr := range b.scope.h.Addrs() {
		bare = append(bare, addr.String())
	}
	if err := a.ConnectLAN(ctx, wrong.PeerID().String(), bare); err == nil {
		t.Fatal("wrong expected peer accepted")
	}
	if len(a.Peers()) != 0 || len(b.Peers()) != 0 {
		t.Fatal("failed authentication created peer evidence")
	}
	introduceTestPeer(t, a, b)
	if err := a.Send(ctx, b.opts.Identity.NostrPublicKey().Hex(), make([]byte, MaxPayload+1)); !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
	stream, err := a.scope.h.NewStream(ctx, b.opts.Identity.PeerID(), deliveryProtocol)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stream.Close() }()
	_ = stream.SetDeadline(time.Now().Add(3 * time.Second))
	var header [5]byte
	header[0] = 1
	binary.BigEndian.PutUint32(header[1:], MaxPayload+1)
	if _, err := stream.Write(header[:]); err != nil {
		t.Fatal(err)
	}
	var ack [1]byte
	if _, err := io.ReadFull(stream, ack[:]); err == nil {
		t.Fatal("oversized frame ACKed")
	}
	if received.Load() != 0 {
		t.Fatal("oversized frame reached callback")
	}
	if err := a.Send(ctx, wrong.NostrPublicKey().Hex(), nil); !errors.Is(err, ErrPeerUnavailable) {
		t.Fatal(err)
	}
	a.scope.mu.Lock()
	a.scope.peers[wrong.NostrPublicKey().Hex()] = a.scope.peers[b.opts.Identity.NostrPublicKey().Hex()]
	a.scope.mu.Unlock()
	if err := a.Send(ctx, wrong.NostrPublicKey().Hex(), nil); !errors.Is(err, ErrPeerUnavailable) {
		t.Fatal("wrong recipient accepted", err)
	}
}

func TestLANReceiveFailureAndPanicNeverACKSuccess(t *testing.T) {
	for _, panics := range []bool{false, true} {
		a := loopbackService(t, "quic-v1", nil)
		b := loopbackService(t, "quic-v1", func(context.Context, string, []byte) error {
			if panics {
				panic("storage failure")
			}
			return errors.New("storage failure")
		})
		startTestService(t, a)
		startTestService(t, b)
		introduceTestPeer(t, a, b)
		if err := a.Send(context.Background(), b.opts.Identity.NostrPublicKey().Hex(), []byte(`{}`)); !errors.Is(err, ErrRejected) {
			t.Fatal("failed callback acknowledged", err)
		}
	}
}

func TestLANCancelUnblocksSendAndJoinsReceive(t *testing.T) {
	entered := make(chan struct{}, 1)
	joined := make(chan struct{})
	a := loopbackService(t, "tcp", nil)
	b := loopbackService(t, "tcp", func(ctx context.Context, _ string, _ []byte) error {
		entered <- struct{}{}
		<-ctx.Done()
		close(joined)
		return ctx.Err()
	})
	startTestService(t, a)
	stopB, _ := startTestService(t, b)
	introduceTestPeer(t, a, b)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- a.Send(ctx, b.opts.Identity.NostrPublicKey().Hex(), []byte(`{}`)) }()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("callback not reached")
	}
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("canceled Send succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("cancellation did not unblock Send")
	}
	stopB()
	select {
	case <-joined:
	case <-time.After(time.Second):
		t.Fatal("service cancellation did not join callback")
	}
}

func TestLANGaterOnlyActualPrefixesAndLoopback(t *testing.T) {
	g := &lanGater{prefixes: []netip.Prefix{netip.MustParsePrefix("10.42.7.0/24"), netip.MustParsePrefix("fd42:1234::/64")}}
	for _, addr := range []string{"/ip4/127.0.0.1/tcp/1", "/ip6/::1/udp/1/quic-v1", "/ip4/10.42.7.8/tcp/1", "/ip6/fd42:1234::9/tcp/1"} {
		if !g.permits(ma.StringCast(addr)) {
			t.Fatal("on-link address denied", addr)
		}
	}
	for _, addr := range []string{"/ip4/10.42.8.1/tcp/1", "/ip4/192.168.1.1/tcp/1", "/ip4/172.16.0.1/tcp/1", "/ip4/203.0.113.1/tcp/1", "/ip4/0.0.0.0/tcp/1", "/ip4/224.0.0.251/udp/5353/quic-v1", "/dns4/untrusted.invalid/tcp/443", "/ip6/fd42:5678::1/tcp/1", "/ip4/127.0.0.1/tcp/1/p2p-circuit"} {
		if g.InterceptAddrDial("", ma.StringCast(addr)) {
			t.Fatal("off-link/indirect address allowed", addr)
		}
	}
	if _, err := g.ResolveDNSComponent(context.Background(), ma.StringCast("/dns4/untrusted.invalid/tcp/443"), 1); err == nil {
		t.Fatal("DNS enabled")
	}
	for i := 0; i < 100; i++ {
		if !g.InterceptAddrDial("", ma.StringCast("/ip4/127.0.0.1/tcp/1")) {
			t.Fatal("candidate checks consumed the actual dial budget")
		}
	}
	if g.allowedDials != 0 {
		t.Fatal("policy-only candidate check counted as transport I/O")
	}
	backend := &countingDialTransport{}
	limited := &dialLimitedTransport{Transport: backend, gater: g}
	id := testIdentity(t).PeerID()
	revoke, err := g.authorize(t.Context(), peer.AddrInfo{ID: id, Addrs: []ma.Multiaddr{ma.StringCast("/ip4/127.0.0.1/tcp/1")}}, dialExplicit, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer revoke()
	for i := 0; i < 8; i++ {
		if _, err := limited.Dial(context.Background(), ma.StringCast("/ip4/127.0.0.1/tcp/1"), id); !errors.Is(err, ErrRejected) {
			t.Fatal("unexpected transport result", err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := limited.Dial(ctx, ma.StringCast("/ip4/127.0.0.1/tcp/1"), id); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("ninth dial did not wait within caller budget", err)
	}
	if backend.calls.Load() != 8 || g.allowedDials != 8 {
		t.Fatal("actual transport dial rate exceeded eight per window")
	}
}

type countingDialTransport struct {
	transport.Transport
	calls atomic.Int32
}

func (t *countingDialTransport) Dial(context.Context, ma.Multiaddr, peer.ID) (transport.CapableConn, error) {
	t.calls.Add(1)
	return nil, ErrRejected
}

func TestLANDialRankingBoundsMultihomedFallback(t *testing.T) {
	addrs := []ma.Multiaddr{
		ma.StringCast("/ip4/10.42.7.8/udp/1/quic-v1"),
		ma.StringCast("/ip4/127.0.0.1/tcp/1"),
		ma.StringCast("/ip4/127.0.0.1/udp/1/quic-v1"),
	}
	for i := 0; i < 20; i++ {
		addrs = append(addrs, ma.StringCast(fmt.Sprintf("/ip4/10.42.7.8/tcp/%d", i+2)))
	}
	ranked := (&lanGater{}).rankAddresses(addrs)
	if len(ranked) != maxAddresses || ranked[0].Addr.String() != "/ip4/127.0.0.1/udp/1/quic-v1" || ranked[1].Addr.String() != "/ip4/127.0.0.1/tcp/1" {
		t.Fatal("unbounded/incorrect local QUIC-to-TCP fallback ordering", ranked)
	}
	for i := 1; i < len(ranked); i++ {
		if ranked[i].Delay-ranked[i-1].Delay <= connectionDialTimeout {
			t.Fatal("multihomed candidates can exhaust peer resource cap in parallel")
		}
	}
}

func TestIntroducedRelayRankingPreservesFallbackWindow(t *testing.T) {
	relay := ma.StringCast("/ip4/203.0.113.8/tcp/4001/p2p/" + testIdentity(t).PeerID().String() + "/p2p-circuit")
	ipv6 := ma.StringCast("/ip6/2001:db8::1/udp/4001/quic-v1")
	addrs := []ma.Multiaddr{relay, ipv6}
	for i := range maxAddresses {
		addrs = append(addrs, ma.StringCast(fmt.Sprintf("/ip4/10.42.7.8/tcp/%d", i+1)))
	}
	g := &lanGater{prefixes: []netip.Prefix{netip.MustParsePrefix("10.42.7.0/24")}}
	ranked := g.rankAddresses(addrs)
	if len(ranked) != maxAddresses || !g.permits(ranked[0].Addr) || !ranked[1].Addr.Equal(ipv6) || !ranked[2].Addr.Equal(relay) || ranked[2].Delay+connectionDialTimeout >= requestTimeout {
		t.Fatal("LAN/IPv6/circuit priority or bounded fallback lost", ranked)
	}
	for i := 1; i < len(ranked); i++ {
		if ranked[i].Delay-ranked[i-1].Delay <= connectionDialTimeout {
			t.Fatal("fallback introduced overlapping peer startup slots", ranked)
		}
	}
}

func TestLANResourceManagerHardCaps(t *testing.T) {
	rm, err := newResourceManager()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rm.Close() }()
	var conns []network.ConnManagementScope
	defer func() {
		for _, c := range conns {
			c.Done()
		}
	}()
	for i := 0; i < MaxConnections; i++ {
		c, err := rm.OpenConnection(network.DirInbound, false, ma.StringCast("/ip4/127.0.0.1/tcp/1"))
		if err != nil {
			t.Fatalf("connection %d: %v", i, err)
		}
		conns = append(conns, c)
	}
	if c, err := rm.OpenConnection(network.DirOutbound, false, ma.StringCast("/ip4/127.0.0.1/tcp/1")); err == nil {
		c.Done()
		t.Fatal("33rd connection allowed")
	}
	var streams []network.StreamManagementScope
	defer func() {
		for _, s := range streams {
			s.Done()
		}
	}()
	for i := 0; i < maxStreams; i++ {
		s, err := rm.OpenStream(peer.ID(fmt.Sprintf("resource-peer-%d", i/8)), network.DirInbound)
		if err != nil {
			t.Fatalf("stream %d: %v", i, err)
		}
		streams = append(streams, s)
	}
	if s, err := rm.OpenStream(peer.ID("extra-peer"), network.DirOutbound); err == nil {
		s.Done()
		t.Fatal("65th stream allowed")
	}
}

func TestLANHostDeniesWANAndDNSBeforeNetworkIO(t *testing.T) {
	s := loopbackService(t, "tcp", nil)
	startTestService(t, s)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	remote := testIdentity(t)
	if err := s.scope.h.Connect(ctx, peer.AddrInfo{ID: remote.PeerID(), Addrs: []ma.Multiaddr{ma.StringCast("/ip4/203.0.113.1/tcp/443")}}); err == nil {
		t.Fatal("WAN dial succeeded")
	}
	s.scope.gater.mu.Lock()
	allowed, denied := s.scope.gater.allowedDials, s.scope.gater.deniedDials
	s.scope.gater.mu.Unlock()
	if allowed != 0 || denied == 0 {
		t.Fatalf("WAN bypassed gate: allowed=%d denied=%d", allowed, denied)
	}
	remote = testIdentity(t)
	if err := s.scope.h.Connect(ctx, peer.AddrInfo{ID: remote.PeerID(), Addrs: []ma.Multiaddr{ma.StringCast("/dns4/untrusted.invalid/tcp/443")}}); err == nil {
		t.Fatal("DNS dial succeeded")
	}
}

func TestLANBoundedRequestAndDiscoveryAdmission(t *testing.T) {
	r := &serviceScope{ctx: context.Background(), gater: &lanGater{}, requests: make(chan struct{}, maxRequests), found: make(chan peer.AddrInfo, discoveryQueue)}
	for i := 0; i < maxRequests; i++ {
		if !r.admit() {
			t.Fatal("early admission failure")
		}
	}
	if r.admit() {
		t.Fatal("request concurrency unbounded")
	}
	for i := 0; i < maxRequests; i++ {
		r.release()
	}
	for i := 0; i < discoveryQueue*2; i++ {
		r.HandlePeerFound(peer.AddrInfo{ID: peer.ID("introduction"), Addrs: []ma.Multiaddr{ma.StringCast("/ip4/127.0.0.1/tcp/1")}})
	}
	if len(r.found) != discoveryQueue {
		t.Fatal("discovery queue not bounded")
	}
}

func TestLANServiceRestartsSameIdentityAndMDNSLifecycle(t *testing.T) {
	s := loopbackService(t, "tcp", nil)
	// Exercise real local mDNS startup and shutdown without relying on multicast
	// reflection for deterministic peer discovery tests.
	s.disableMDNSForTest = false
	for i := 0; i < 2; i++ {
		cancel, done := startTestService(t, s)
		if s.scope.h.ID() != s.opts.Identity.PeerID() {
			t.Fatal("restart changed identity")
		}
		if err := s.Run(context.Background()); err == nil {
			t.Fatal("concurrent Run accepted")
		}
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("Run did not join")
		}
		if s.Ready() || len(s.Peers()) != 0 || len(s.Addresses()) != 0 {
			t.Fatal("stopped service still ready")
		}
	}
}

func TestConnectLANPublicInputBoundsAndPolicy(t *testing.T) {
	a, b := loopbackService(t, "tcp", nil), loopbackService(t, "tcp", nil)
	startTestService(t, a)
	startTestService(t, b)
	id := b.opts.Identity.PeerID().String()
	address := b.Addresses()[0]
	for _, tc := range []struct {
		name, id string
		addrs    []string
	}{
		{"empty", id, nil},
		{"too-many", id, []string{address, address, address, address, address}},
		{"long-address", id, []string{strings.Repeat("x", 513)}},
		{"long-peer", strings.Repeat("x", 129), []string{address}},
		{"invalid-peer", "invalid", []string{address}},
		{"invalid-address", id, []string{"not-a-multiaddr"}},
		{"WAN", id, []string{"/ip4/203.0.113.1/tcp/443"}},
		{"DNS", id, []string{"/dns4/untrusted.invalid/tcp/443"}},
		{"mixed-WAN", id, []string{address, "/ip4/203.0.113.1/tcp/443"}},
		{"wrong-suffix", a.opts.Identity.PeerID().String(), []string{address}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := a.ConnectLAN(context.Background(), tc.id, tc.addrs); err == nil {
				t.Fatal("invalid introduction accepted")
			}
		})
	}
	if len(a.Peers()) != 0 || len(b.Peers()) != 0 {
		t.Fatal("invalid introduction produced peer evidence")
	}
	a.scope.gater.mu.Lock()
	dials := a.scope.gater.allowedDials
	a.scope.gater.mu.Unlock()
	if dials != 0 {
		t.Fatal("invalid public input reached dialer")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := a.ConnectLAN(ctx, id, []string{address}); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled introduction", err)
	}
	for i := 0; i < maxRequests; i++ {
		if !a.scope.admit() {
			t.Fatal("request admission unexpectedly full")
		}
	}
	err := a.ConnectLAN(context.Background(), id, []string{address})
	for i := 0; i < maxRequests; i++ {
		a.scope.release()
	}
	if !errors.Is(err, ErrBusy) {
		t.Fatal("public introduction bypassed request cap", err)
	}
	introduceTestPeer(t, a, b)
	for _, addr := range b.Addresses() {
		info, err := peer.AddrInfoFromP2pAddr(ma.StringCast(addr))
		if err != nil || info.ID.String() != id {
			t.Fatal("shareable address lacks own peer ID", addr, err)
		}
	}
}

func TestConnectLANRunCancellationJoinsIntroduction(t *testing.T) {
	a, b := loopbackService(t, "tcp", nil), loopbackService(t, "tcp", nil)
	stopA, runDone := startTestService(t, a)
	startTestService(t, b)
	entered, release, handlerDone := make(chan struct{}), make(chan struct{}), make(chan struct{})
	b.scope.h.SetStreamHandler(deliveryProtocol, func(stream network.Stream) {
		defer close(handlerDone)
		defer func() { _ = stream.Close() }()
		close(entered)
		<-release
	})
	t.Cleanup(func() {
		close(release)
		select {
		case <-handlerDone:
		case <-time.After(time.Second):
			t.Error("test receiver did not join")
		}
	})
	result := make(chan error, 1)
	go func() { result <- a.ConnectLAN(context.Background(), b.opts.Identity.PeerID().String(), b.Addresses()) }()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("introduction did not reach handshake")
	}
	stopA()
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("unacknowledged introduction succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("Run cancellation did not unblock ConnectLAN")
	}
	select {
	case err := <-runDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("Run did not join public introduction")
	}
}

func TestWorksWithInternetPathAbsent(t *testing.T) {
	if testing.Short() {
		t.Skip("60-second I8 idle audit")
	}
	s := loopbackService(t, "quic-v1", nil)
	s.disableMDNSForTest = false
	// Keep real multicast enabled but give this zero-peer idle audit its own
	// service namespace. Other packages and running installations share the LAN;
	// discovering them would legitimately initiate authenticated local dials.
	s.mdnsServiceForTest = "_beacon-" + strings.ToLower(rand.Text()) + "._udp"
	cancel, done := startTestService(t, s)
	r := s.scope
	timer := time.NewTimer(60 * time.Second)
	defer timer.Stop()
	select {
	case <-timer.C:
	case err := <-done:
		t.Fatal("idle service exited", err)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("idle scope did not join")
	}
	r.gater.mu.Lock()
	defer r.gater.mu.Unlock()
	if r.gater.allowedDials != 0 || r.gater.deniedDials != 0 {
		t.Fatalf("unexpected idle dial attempts: allowed=%d denied=%d", r.gater.allowedDials, r.gater.deniedDials)
	}
	t.Log("60 seconds with real local mDNS: zero outbound peer dial attempts, no internet path configured")
}
