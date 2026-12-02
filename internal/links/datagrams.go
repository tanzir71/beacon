package links

import (
	"bytes"
	"context"
	"math"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/record"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/identity"
)

const discoveryMagic = "BEACON3|DISCOVER|"

// LegacyPeer is an unsigned observation, never authenticated peer/reach evidence.
// The listener never replies, dials or assigns a messaging key to this record.
type LegacyPeer struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Address  string    `json:"address"`
	Port     int       `json:"port"`
	LastSeen time.Time `json:"lastSeen"`
	Legacy   bool      `json:"legacy"`
}

type discoveryTarget struct {
	address netip.AddrPort
	prefix  netip.Prefix
}
type datagramSettings struct {
	modern, legacy string
	targets        []discoveryTarget
}
type discoverySeen struct {
	sequence uint64
	at       time.Time
}
type datagramScope struct {
	modern, legacy *net.UDPConn
	gater          *lanGater
	mu             sync.Mutex
	window         time.Time
	inputs         int
	seen           map[peer.ID]discoverySeen
	legacyPeers    map[string]LegacyPeer
}

func discoveryPacket(id *identity.Identity, addresses []ma.Multiaddr, now time.Time) ([]byte, error) {
	if id == nil || len(addresses) == 0 || len(addresses) > maxPublicAddresses || now.UnixNano() <= 0 {
		return nil, i18n.Errorf("transport.errorLinksInvalidDiscoveryIntroduction")
	}
	rec := &peer.PeerRecord{PeerID: id.PeerID(), Addrs: addresses, Seq: uint64(now.UnixNano())} // #nosec G115 -- nonnegative UnixNano checked above.
	envelope, err := record.Seal(rec, id.Libp2pPrivateKey())
	if err != nil {
		return nil, err
	}
	encoded, err := envelope.Marshal()
	if err != nil {
		return nil, err
	}
	packet := append([]byte(discoveryMagic), encoded...)
	if len(packet) > maxDiscoveryPacket {
		return nil, i18n.Errorf("transport.errorLinksDiscoveryPacketExceeds1200Bytes")
	}
	return packet, nil
}

func (g *lanGater) onLinkIP(ip netip.Addr) bool {
	if !ip.IsValid() || ip.IsUnspecified() || ip.IsMulticast() || ip.Is4In6() {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	for _, prefix := range g.prefixes {
		if prefix.Contains(ip) {
			return true
		}
	}
	return false
}

func decodeDiscovery(packet []byte, source netip.Addr, gater *lanGater, now time.Time) (peer.AddrInfo, uint64, error) {
	invalid := i18n.Errorf("transport.errorLinksInvalidSignedLANAnnouncement")
	if len(packet) > maxDiscoveryPacket || !bytes.HasPrefix(packet, []byte(discoveryMagic)) || !source.Is4() || !gater.onLinkIP(source) {
		return peer.AddrInfo{}, 0, invalid
	}
	envelope, raw, err := record.ConsumeEnvelope(packet[len(discoveryMagic):], peer.PeerRecordEnvelopeDomain)
	if err != nil {
		return peer.AddrInfo{}, 0, invalid
	}
	rec, ok := raw.(*peer.PeerRecord)
	if !ok || rec.Seq > math.MaxInt64 || rec.Seq == 0 || len(rec.Addrs) == 0 || len(rec.Addrs) > maxPublicAddresses {
		return peer.AddrInfo{}, 0, invalid
	}
	stamp := time.Unix(0, int64(rec.Seq)) // #nosec G115 -- bounded to MaxInt64 above.
	if now.Sub(stamp) > discoveryPacketFreshness || stamp.Sub(now) > discoveryClockSkew {
		return peer.AddrInfo{}, 0, invalid
	}
	id, err := peer.IDFromPublicKey(envelope.PublicKey)
	if err != nil || id != rec.PeerID {
		return peer.AddrInfo{}, 0, invalid
	}
	if _, err := transportNostrKey(envelope.PublicKey); err != nil {
		return peer.AddrInfo{}, 0, invalid
	}
	canonical, err := rec.MarshalRecord()
	if err != nil || !bytes.Equal(canonical, envelope.RawPayload) {
		return peer.AddrInfo{}, 0, invalid
	}
	seen := make(map[string]bool)
	for _, addr := range rec.Addrs {
		if !gater.permits(addr) || len(addr.String()) > maxAddressLength || seen[addr.String()] {
			return peer.AddrInfo{}, 0, invalid
		}
		seen[addr.String()] = true
		text, err := addr.ValueForProtocol(ma.P_IP4)
		if err != nil || text != source.String() {
			return peer.AddrInfo{}, 0, invalid
		}
		parts := ma.Split(addr)
		port, err := strconv.ParseUint(parts[1].Value(), 10, 16)
		if err != nil || port == 0 {
			return peer.AddrInfo{}, 0, invalid
		}
	}
	return peer.AddrInfo{ID: id, Addrs: rec.Addrs}, rec.Seq, nil
}

func decodeLegacy(packet []byte, source netip.Addr, gater *lanGater, now time.Time) (LegacyPeer, error) {
	invalid := i18n.Errorf("transport.errorLinksInvalidLegacyLANObservation")
	if len(packet) > maxLegacyPacket || !source.Is4() || !gater.onLinkIP(source) || !utf8.Valid(packet) {
		return LegacyPeer{}, invalid
	}
	parts := strings.Split(string(packet), "|")
	if len(parts) != 5 || parts[0] != "BEACON2" || parts[1] != "DISCOVER" || len(parts[2]) == 0 || len(parts[2]) > 64 || len(parts[3]) == 0 || len(parts[3]) > 128 || strings.TrimSpace(parts[3]) == "" {
		return LegacyPeer{}, invalid
	}
	for _, r := range parts[2] {
		if !strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-", r) {
			return LegacyPeer{}, invalid
		}
	}
	for _, r := range parts[3] {
		if unicode.IsControl(r) {
			return LegacyPeer{}, invalid
		}
	}
	port, err := strconv.ParseUint(parts[4], 10, 16)
	if err != nil || port == 0 || strconv.FormatUint(port, 10) != parts[4] {
		return LegacyPeer{}, invalid
	}
	return LegacyPeer{ID: parts[2], Name: parts[3], Address: source.String(), Port: int(port), LastSeen: now.UTC(), Legacy: true}, nil
}

func broadcastTargets(prefixes []netip.Prefix) []discoveryTarget {
	result := []discoveryTarget{}
	seen := make(map[netip.Addr]bool)
	for _, prefix := range prefixes {
		prefix = prefix.Masked()
		if !prefix.IsValid() || !prefix.Addr().Is4() || prefix.Addr().IsLoopback() || prefix.Bits() < 1 || prefix.Bits() > 30 {
			continue
		}
		ip := prefix.Addr().As4()
		for bit := prefix.Bits(); bit < 32; bit++ {
			ip[bit/8] |= 1 << uint(7-bit%8)
		}
		address := netip.AddrFrom4(ip)
		if seen[address] {
			continue
		}
		seen[address] = true
		result = append(result, discoveryTarget{address: netip.AddrPortFrom(address, discoveryPort), prefix: prefix})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].address.Compare(result[j].address) < 0 })
	if len(result) > maxBroadcastTargets {
		result = result[:maxBroadcastTargets]
	}
	return result
}

func (s *Service) claimBroadcast(now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.lastBroadcast.IsZero() && now.Sub(s.lastBroadcast) < discoveryInterval {
		return false
	}
	s.lastBroadcast = now
	return true
}

func (s *Service) broadcastDelay(now time.Time) time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	if delay := discoveryInterval - now.Sub(s.lastBroadcast); delay > 0 {
		return delay
	}
	return 0
}

func (d *datagramScope) admitInput(now time.Time) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.window.IsZero() || now.Sub(d.window) >= time.Second {
		d.window = now
		d.inputs = 0
	}
	if d.inputs >= discoveryInputsPerSecond {
		return false
	}
	d.inputs++
	return true
}

func (d *datagramScope) acceptSequence(id peer.ID, seq uint64, now time.Time) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	for key, value := range d.seen {
		if now.Sub(value.at) > peerFreshness {
			delete(d.seen, key)
		}
	}
	previous, exists := d.seen[id]
	if exists && seq <= previous.sequence || !exists && len(d.seen) >= maxPeers {
		return false
	}
	d.seen[id] = discoverySeen{sequence: seq, at: now}
	return true
}

func (d *datagramScope) observeLegacy(p LegacyPeer, now time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for key, value := range d.legacyPeers {
		if now.Sub(value.LastSeen) > peerFreshness {
			delete(d.legacyPeers, key)
		}
	}
	key := p.Address + "/" + p.ID
	if _, exists := d.legacyPeers[key]; !exists && len(d.legacyPeers) >= maxLegacyPeers {
		return
	}
	d.legacyPeers[key] = p
}

// LegacyPeers returns only fresh unsigned observations and never modern peers.
func (s *Service) LegacyPeers() []LegacyPeer {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := []LegacyPeer{}
	if s.scope == nil || s.scope.ctx.Err() != nil || s.scope.datagrams == nil {
		return result
	}
	d := s.scope.datagrams
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, p := range d.legacyPeers {
		if time.Since(p.LastSeen) <= peerFreshness {
			result = append(result, p)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Address == result[j].Address {
			return result[i].ID < result[j].ID
		}
		return result[i].Address < result[j].Address
	})
	return result
}

func listenDatagram(ctx context.Context, address string) (*net.UDPConn, error) {
	config := net.ListenConfig{Control: reuseDiscoverySocket}
	connection, err := config.ListenPacket(ctx, "udp4", address)
	if err != nil {
		return nil, err
	}
	udp, ok := connection.(*net.UDPConn)
	if !ok {
		_ = connection.Close()
		return nil, i18n.Errorf("transport.errorLinksDiscoveryRequiresUDP")
	}
	return udp, nil
}

func (s *Service) startDatagrams(r *serviceScope) error {
	if !r.gater.ordinaryLANAllowed() {
		return nil
	}
	settings := datagramSettings{modern: net.JoinHostPort("", strconv.Itoa(discoveryPort)), legacy: net.JoinHostPort("", strconv.Itoa(legacyDiscoveryPort)), targets: broadcastTargets(r.gater.broadcastPrefixes)}
	if s.datagramsForTest != nil {
		settings = *s.datagramsForTest
	}
	modern, err := listenDatagram(r.ctx, settings.modern)
	if err != nil {
		return i18n.Errorf("transport.errorLinksSignedUDPListener", err)
	}
	legacy, err := listenDatagram(r.ctx, settings.legacy)
	if err != nil {
		_ = modern.Close()
		return i18n.Errorf("transport.errorLinksLegacyUDPListener", err)
	}
	d := &datagramScope{modern: modern, legacy: legacy, gater: r.gater, seen: make(map[peer.ID]discoverySeen), legacyPeers: make(map[string]LegacyPeer)}
	r.datagrams = d
	start := func(work func() error) {
		r.wg.Add(1)
		go func() {
			defer r.wg.Done()
			defer func() {
				if failure := recover(); failure != nil {
					select {
					case r.failures <- i18n.Errorf("transport.errorLinksDiscoveryWorkerPanicked", failure):
					default:
					}
				}
			}()
			if err := work(); err != nil && r.ctx.Err() == nil {
				select {
				case r.failures <- err:
				default:
				}
			}
		}()
	}
	start(func() error { return d.receive(r, modern, false) })
	start(func() error { return d.receive(r, legacy, true) })
	if len(settings.targets) > 0 {
		start(func() error { return s.announce(r, settings.targets) })
	}
	return nil
}

func (d *datagramScope) receive(r *serviceScope, connection *net.UDPConn, legacy bool) error {
	var packet [maxDiscoveryPacket + 1]byte
	for {
		n, source, err := connection.ReadFromUDPAddrPort(packet[:])
		if err != nil {
			if isDatagramTruncated(err) {
				continue
			}
			return err
		}
		now := time.Now()
		ip := source.Addr().Unmap()
		if n > maxDiscoveryPacket || !d.gater.onLinkIP(ip) || !d.admitInput(now) {
			continue
		}
		if legacy {
			if p, err := decodeLegacy(packet[:n], ip, d.gater, now); err == nil {
				d.observeLegacy(p, now)
			}
			continue
		}
		info, seq, err := decodeDiscovery(packet[:n], ip, d.gater, now)
		if err == nil && info.ID != r.localID && d.acceptSequence(info.ID, seq, now) {
			r.HandlePeerFound(info)
		}
	}
}

func announcementAddresses(candidates []ma.Multiaddr, prefix netip.Prefix, gater *lanGater) (netip.Addr, []ma.Multiaddr) {
	var source netip.Addr
	addresses := []ma.Multiaddr{}
	for _, addr := range candidates {
		text, err := addr.ValueForProtocol(ma.P_IP4)
		if err != nil {
			continue
		}
		ip, err := netip.ParseAddr(text)
		if err != nil || !prefix.Contains(ip) || !gater.permits(addr) {
			continue
		}
		if !source.IsValid() || ip.Compare(source) < 0 {
			source = ip
			addresses = nil
		}
		if ip == source {
			addresses = append(addresses, addr)
		}
	}
	sort.Slice(addresses, func(i, j int) bool { return addresses[i].String() < addresses[j].String() })
	if len(addresses) > maxPublicAddresses {
		addresses = addresses[:maxPublicAddresses]
	}
	return source, addresses
}

func (g *lanGater) sendAnnouncement(ctx context.Context, source netip.Addr, target discoveryTarget, packet []byte) error {
	if !g.ordinaryLANAllowed() {
		return ErrDialPolicy
	}
	if !g.onLinkIP(source) || !g.onLinkIP(target.address.Addr()) || !source.Is4() || !target.prefix.Contains(source) || !target.prefix.Contains(target.address.Addr()) || len(packet) > maxDiscoveryPacket {
		return errLANOnly
	}
	connection, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.AddrPortFrom(source, 0)))
	if err != nil {
		return err
	}
	defer func() { _ = connection.Close() }()
	canceled := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { _ = connection.Close(); close(canceled) })
	defer func() {
		if !stop() {
			<-canceled
		}
	}()
	if err := connection.SetWriteDeadline(time.Now().Add(time.Second)); err != nil {
		return err
	}
	_, err = connection.WriteToUDPAddrPort(packet, target.address)
	return err
}

func (s *Service) announce(r *serviceScope, targets []discoveryTarget) error {
	timer := time.NewTimer(s.broadcastDelay(time.Now()))
	defer timer.Stop()
	cursor := 0
	for {
		select {
		case <-r.ctx.Done():
			return nil
		case <-timer.C:
			target := targets[cursor%len(targets)]
			cursor++
			source, addresses := announcementAddresses(r.h.Addrs(), target.prefix, r.gater)
			now := time.Now()
			if len(addresses) > 0 && s.claimBroadcast(now) {
				packet, err := discoveryPacket(s.opts.Identity, addresses, now)
				if err != nil {
					return err
				}
				if err := r.gater.sendAnnouncement(r.ctx, source, target, packet); err != nil {
					return err
				}
			}
			delay := s.broadcastDelay(time.Now())
			if delay <= 0 {
				delay = discoveryInterval
			}
			timer.Reset(delay)
		}
	}
}
