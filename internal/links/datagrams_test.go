package links

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/record"
	ma "github.com/multiformats/go-multiaddr"
)

func TestSignedDiscoveryBindsKeyAddressTimeAndContainsNoName(t *testing.T) {
	s := loopbackService(t, "tcp", nil)
	now := time.Now()
	address := ma.StringCast("/ip4/127.0.0.1/tcp/34567")
	packet, err := discoveryPacket(s.opts.Identity, []ma.Multiaddr{address}, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(packet) > maxDiscoveryPacket || bytes.Contains(packet, []byte(s.opts.DisplayName)) || bytes.HasPrefix(packet, []byte("BEACON2|")) {
		t.Fatal("announcement leaked name, exceeded size or emitted legacy format")
	}
	envelope, raw, err := record.ConsumeEnvelope(packet[len(discoveryMagic):], peer.PeerRecordEnvelopeDomain)
	if err != nil || !envelope.PublicKey.Equals(s.opts.Identity.Libp2pPrivateKey().GetPublic()) || raw.(*peer.PeerRecord).PeerID != s.opts.Identity.PeerID() {
		t.Fatal("not a standard signed peer record", err)
	}
	g := &lanGater{}
	source := netip.MustParseAddr("127.0.0.1")
	info, seq, err := decodeDiscovery(packet, source, g, now)
	if err != nil || info.ID != s.opts.Identity.PeerID() || seq == 0 || len(info.Addrs) != 1 {
		t.Fatalf("announcement not decoded: %v %v", info, err)
	}
	for _, tc := range []struct {
		name   string
		packet []byte
		source netip.Addr
		at     time.Time
	}{
		{"expired", packet, source, now.Add(time.Minute)},
		{"future", packet, source, now.Add(-time.Minute)},
		{"off-link source", packet, netip.MustParseAddr("203.0.113.8"), now},
		{"different source", packet, netip.MustParseAddr("127.0.0.2"), now},
		{"oversized", bytes.Repeat([]byte("x"), maxDiscoveryPacket+1), source, now},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := decodeDiscovery(tc.packet, tc.source, g, tc.at); err == nil {
				t.Fatal("invalid announcement accepted")
			}
		})
	}
	tampered := bytes.Clone(packet)
	tampered[len(tampered)-1] ^= 1
	if _, _, err := decodeDiscovery(tampered, source, g, now); err == nil {
		t.Fatal("tampered signature accepted")
	}
	other := testIdentity(t)
	wrong := &peer.PeerRecord{PeerID: s.opts.Identity.PeerID(), Seq: seq, Addrs: []ma.Multiaddr{address}}
	sealed, err := record.Seal(wrong, other.Libp2pPrivateKey())
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := sealed.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := decodeDiscovery(append([]byte(discoveryMagic), encoded...), source, g, now); err == nil {
		t.Fatal("record signed by a different identity accepted")
	}
	for _, text := range []string{"/ip4/203.0.113.1/tcp/1234", "/dns4/untrusted.invalid/tcp/1234", "/ip4/127.0.0.1/tcp/0"} {
		bad, err := discoveryPacket(s.opts.Identity, []ma.Multiaddr{ma.StringCast(text)}, now)
		if err == nil {
			if _, _, err := decodeDiscovery(bad, source, g, now); err == nil {
				t.Fatalf("unsafe signed address accepted: %s", text)
			}
		}
	}
}

func TestDiscoveryBroadcastBudgetAndLocalTargets(t *testing.T) {
	s := NewService(Options{})
	now := time.Now()
	if !s.claimBroadcast(now) || s.claimBroadcast(now.Add(5*time.Second-time.Nanosecond)) || !s.claimBroadcast(now.Add(5*time.Second)) {
		t.Fatal("broadcast exceeded one per five seconds")
	}
	targets := broadcastTargets([]netip.Prefix{netip.MustParsePrefix("192.168.4.0/24"), netip.MustParsePrefix("192.168.4.0/24"), netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("10.0.0.0/31"), netip.MustParsePrefix("::1/128")})
	if len(targets) != 1 || targets[0].address != netip.MustParseAddrPort("192.168.4.255:50505") {
		t.Fatalf("unsafe/duplicate broadcast targets: %v", targets)
	}
}

func TestAnnouncementUsesOneExplicitLocalSource(t *testing.T) {
	prefix := netip.MustParsePrefix("192.168.4.0/24")
	g := &lanGater{prefixes: []netip.Prefix{prefix}}
	source, addresses := announcementAddresses([]ma.Multiaddr{ma.StringCast("/ip4/192.168.4.20/tcp/1234"), ma.StringCast("/ip4/192.168.4.10/tcp/2345"), ma.StringCast("/ip4/192.168.4.10/udp/3456/quic-v1"), ma.StringCast("/ip4/203.0.113.1/tcp/443")}, prefix, g)
	if source != netip.MustParseAddr("192.168.4.10") || len(addresses) != 2 {
		t.Fatalf("mixed or invalid source candidates: %v %v", source, addresses)
	}
	for _, addr := range addresses {
		ip, err := addr.ValueForProtocol(ma.P_IP4)
		if err != nil || ip != source.String() {
			t.Fatal("announcement source differs from its signed addresses")
		}
	}
}

func TestDiscoverySocketsShareLoopbackBroadcast(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	first, err := listenDatagram(ctx, ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = first.Close() }()
	second, err := listenDatagram(ctx, first.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = second.Close() }()
	client, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	if _, err := client.WriteToUDP([]byte("local fixture"), &net.UDPAddr{IP: net.ParseIP("127.255.255.255"), Port: first.LocalAddr().(*net.UDPAddr).Port}); err != nil {
		t.Fatal(err)
	}
	for _, connection := range []*net.UDPConn{first, second} {
		_ = connection.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		var data [32]byte
		if n, _, err := connection.ReadFromUDP(data[:]); err != nil || string(data[:n]) != "local fixture" {
			t.Fatalf("broadcast was not shared: %q %v", data[:n], err)
		}
	}
}

func TestLegacyDiscoveryParsingNeverBecomesAuthenticatedEvidence(t *testing.T) {
	now := time.Now()
	source := netip.MustParseAddr("127.0.0.1")
	valid := []byte("BEACON2|DISCOVER|old-123|A legacy neighbour|8080")
	p, err := decodeLegacy(valid, source, &lanGater{}, now)
	if err != nil || p.ID != "old-123" || p.Name != "A legacy neighbour" || p.Port != 8080 || !p.Legacy {
		t.Fatalf("legacy observation: %+v %v", p, err)
	}
	for _, data := range []string{"BEACON2|DISCOVER|x|name|0", "BEACON2|DISCOVER|x|name|65536", "BEACON2|DISCOVER|x|name|0080", "BEACON2|DISCOVER|x|name\n|80", "BEACON2|DISCOVER|x|name|80|extra", "BEACON2|HELLO|x|name|80", "BEACON2|DISCOVER|../x|name|80"} {
		if _, err := decodeLegacy([]byte(data), source, &lanGater{}, now); err == nil {
			t.Fatalf("malformed legacy input accepted: %q", data)
		}
	}
	if _, err := decodeLegacy(valid, netip.MustParseAddr("203.0.113.1"), &lanGater{}, now); err == nil {
		t.Fatal("off-link legacy source accepted")
	}
}

func datagramService(t *testing.T) *Service {
	t.Helper()
	s := loopbackService(t, "tcp", nil)
	s.datagramsForTest = &datagramSettings{modern: "127.0.0.1:0", legacy: "127.0.0.1:0"}
	return s
}

func TestTwoNodesDiscoverThroughSignedUDPWithoutMDNS(t *testing.T) {
	a, b := datagramService(t), datagramService(t)
	startTestService(t, a)
	b.datagramsForTest.targets = []discoveryTarget{{address: a.scope.datagrams.modern.LocalAddr().(*net.UDPAddr).AddrPort(), prefix: netip.MustParsePrefix("127.0.0.0/8")}}
	start := time.Now()
	startTestService(t, b)
	for time.Since(start) < 5*time.Second {
		if len(a.Peers()) == 1 && len(b.Peers()) == 1 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if len(a.Peers()) != 1 || len(b.Peers()) != 1 {
		t.Fatal("signed UDP did not establish reciprocal authenticated evidence within five seconds")
	}
	if a.Peers()[0].NostrPublicKey != b.opts.Identity.NostrPublicKey().Hex() || a.Peers()[0].Evidence != "authenticated-lan-stream" {
		t.Fatal("a UDP hint was confused with stream authentication")
	}
}

func TestLegacyUDPIsReadOnlyBoundedAndJoined(t *testing.T) {
	s := datagramService(t)
	stop, done := startTestService(t, s)
	client, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	if _, err := client.WriteToUDPAddrPort([]byte("BEACON2|DISCOVER|old-node|Legacy name|8080"), s.scope.datagrams.legacy.LocalAddr().(*net.UDPAddr).AddrPort()); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for len(s.LegacyPeers()) == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	peers := s.LegacyPeers()
	if len(peers) != 1 || !peers[0].Legacy || peers[0].Name != "Legacy name" || len(s.Peers()) != 0 {
		t.Fatalf("legacy UDP evidence: %+v", peers)
	}
	_ = client.SetReadDeadline(time.Now().Add(80 * time.Millisecond))
	var body [1201]byte
	if _, _, err := client.ReadFromUDPAddrPort(body[:]); err == nil {
		t.Fatal("legacy listener replied")
	}
	s.scope.gater.mu.Lock()
	dials := s.scope.gater.allowedDials
	s.scope.gater.mu.Unlock()
	if dials != 0 {
		t.Fatal("legacy input initiated a dial")
	}
	encoded, err := json.Marshal(peers)
	if err != nil || strings.Contains(string(encoded), "nostrPublicKey") {
		t.Fatal("legacy peer claimed a messaging identity")
	}
	stop()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("UDP workers were not joined")
	}
	if len(s.LegacyPeers()) != 0 {
		t.Fatal("stopped service retained legacy presence")
	}
}

func TestDiscoverySocketFailureJoinsScopeAndAllowsRestart(t *testing.T) {
	s := datagramService(t)
	_, done := startTestService(t, s)
	legacy := s.scope.datagrams.legacy
	if err := s.scope.datagrams.modern.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("unexpected UDP failure hidden")
		}
	case <-time.After(time.Second):
		t.Fatal("UDP failure did not join Links")
	}
	if s.Ready() {
		t.Fatal("failed discovery scope remained ready")
	}
	if err := legacy.SetReadDeadline(time.Now()); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("sibling UDP socket remained open: %v", err)
	}
	startTestService(t, s)
	if s.scope.h.ID() != s.opts.Identity.PeerID() {
		t.Fatal("UDP restart changed identity")
	}
}

func TestOversizedUDPDoesNotStopDiscovery(t *testing.T) {
	s := datagramService(t)
	_, done := startTestService(t, s)
	client, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	modern, legacy := s.scope.datagrams.modern.LocalAddr().(*net.UDPAddr).AddrPort(), s.scope.datagrams.legacy.LocalAddr().(*net.UDPAddr).AddrPort()
	for _, address := range []netip.AddrPort{modern, legacy} {
		if _, err := client.WriteToUDPAddrPort(bytes.Repeat([]byte("x"), 3000), address); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := client.WriteToUDPAddrPort([]byte("BEACON2|DISCOVER|after-big|Still receiving|8080"), legacy); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-done:
			t.Fatalf("oversized UDP stopped Links: %v", err)
		default:
		}
		if len(s.LegacyPeers()) == 1 {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("valid packet was not accepted after oversized input")
}

func TestUDPDiscoveryReplayInputAndCacheLimits(t *testing.T) {
	d := &datagramScope{gater: &lanGater{}, seen: make(map[peer.ID]discoverySeen), legacyPeers: make(map[string]LegacyPeer)}
	now := time.Now()
	for i := 0; i < discoveryInputsPerSecond; i++ {
		if !d.admitInput(now) {
			t.Fatal("early input refusal")
		}
	}
	if d.admitInput(now) || !d.admitInput(now.Add(time.Second)) {
		t.Fatal("unbounded UDP input rate")
	}
	id := testIdentity(t).PeerID()
	if !d.acceptSequence(id, 10, now) || d.acceptSequence(id, 10, now) || d.acceptSequence(id, 9, now) || !d.acceptSequence(id, 11, now) {
		t.Fatal("replayed/old sequence accepted")
	}
	for i := 0; i < maxPeers-1; i++ {
		if !d.acceptSequence(peer.ID("fixture-"+strconv.Itoa(i)), 1, now) {
			t.Fatal("early cache refusal")
		}
	}
	if len(d.seen) != maxPeers || d.acceptSequence(peer.ID("over-limit"), 1, now) {
		t.Fatal("signed hint cache unbounded")
	}
	if !d.acceptSequence(peer.ID("after-expiry"), 1, now.Add(peerFreshness+time.Nanosecond)) || len(d.seen) != 1 {
		t.Fatal("signed hint cache did not expire")
	}
	for i := 0; i < maxLegacyPeers+1; i++ {
		d.observeLegacy(LegacyPeer{ID: strconv.Itoa(i), Address: "127.0.0.1", LastSeen: now, Legacy: true}, now)
	}
	if len(d.legacyPeers) != maxLegacyPeers {
		t.Fatal("legacy cache unbounded")
	}
	d.observeLegacy(LegacyPeer{ID: "fresh", Address: "127.0.0.1", LastSeen: now.Add(peerFreshness + time.Nanosecond)}, now.Add(peerFreshness+time.Nanosecond))
	if len(d.legacyPeers) != 1 {
		t.Fatal("legacy cache did not expire")
	}
}
