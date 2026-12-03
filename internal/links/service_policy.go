package links

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/libp2p/go-libp2p/core/control"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
	"github.com/tanzir71/beacon/internal/links/policy"
)

// Fixed B1 limits. These are LAN-only, not the later WAN traffic policy.
const (
	MaxPayload               = 256 << 10
	MaxConnections           = policy.MaxConnections
	maxStreams               = policy.MaxStreams
	maxRequests              = policy.MaxRequests
	maxPeers                 = policy.MaxPeers
	maxAddresses             = policy.MaxAddresses
	maxPublicAddresses       = policy.MaxPublicAddresses
	maxAddressLength         = 512
	maxPeerIDLength          = 128
	discoveryQueue           = 64
	requestTimeout           = 10 * time.Second
	connectionDialTimeout    = 3 * time.Second
	peerFreshness            = 2 * time.Minute
	discoveryPort            = 50505
	legacyDiscoveryPort      = 50504
	discoveryInterval        = 5 * time.Second
	discoveryPacketFreshness = 30 * time.Second
	discoveryClockSkew       = 5 * time.Second
	maxDiscoveryPacket       = 1200
	maxLegacyPacket          = 512
	maxLegacyPeers           = 64
	maxBroadcastTargets      = 8
	discoveryInputsPerSecond = 64
)

var errLANOnly = i18n.Errorf("transport.errorLinksOnlyDirectOnLinkIPAddressesArePermitted")

type lanGater struct {
	lifetime            context.Context
	sourceNowForTest    func() time.Time
	allowOutbound       func() bool
	allowWAN            func() bool
	allowMailbox        func() bool
	incomingChoice      func(string) bool
	traffic             *policy.TrafficBudget
	lighthouse          lighthouse.Grant
	publicContext       context.Context
	observationReady    atomic.Bool
	relayReady          atomic.Bool
	mailboxReady        atomic.Pointer[mailboxReadiness]
	relayClient         atomic.Pointer[relayClientScope]
	tcpListeners        atomic.Pointer[tcpListenerSource]
	observationCallback *observationCallback
	connectionLimit     int
	prefixes            []netip.Prefix
	broadcastPrefixes   []netip.Prefix
	mu                  sync.Mutex
	window              time.Time
	dials               int
	allowedDials        uint64
	deniedDials         uint64
	// Ownership extends through transport cleanup, beyond a cancelled swarm
	// request. TCP and QUIC share this per-peer reservation boundary.
	pendingDials     map[peer.ID]chan struct{}
	authorizations   map[peer.ID]*dialAuthorization
	incoming         map[peer.ID]*incomingAuthorization
	incomingByIP     map[netip.Addr][]*incomingAuthorization
	outgoing         map[peerSocketKey]*peerDialSession
	acceptedTCP      map[string]*acceptedPeerTCP
	incomingQUIC     map[peerSocketKey]*incomingPeerQUIC
	sourceCounts     policy.Counts
	reachFailures    map[reachFailureKey]reachFailure
	topologyLists    atomic.Pointer[nativeTopologyLists]
	topologyObserver atomic.Pointer[nativeTopologyObserver]
	packets          quicPacketCounts
}

func (g *lanGater) sourceNow() time.Time {
	if g.sourceNowForTest != nil {
		return g.sourceNowForTest()
	}
	return time.Now()
}

func (g *lanGater) beginDial(ctx context.Context, id peer.ID) (func(), error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		g.mu.Lock()
		active := g.pendingDials[id]
		if active == nil {
			if g.pendingDials == nil {
				g.pendingDials = make(map[peer.ID]chan struct{})
			}
			active = make(chan struct{})
			g.pendingDials[id] = active
			g.mu.Unlock()
			return func() {
				g.mu.Lock()
				defer g.mu.Unlock()
				delete(g.pendingDials, id)
				close(active)
			}, nil
		}
		g.mu.Unlock()
		select {
		case <-active:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func interfacePolicy() (*lanGater, []ma.Multiaddr, error) {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil, nil, err
	}
	g := &lanGater{}
	var listen []ma.Multiaddr
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			return nil, nil, err
		}
		for _, addr := range addrs {
			prefix, err := netip.ParsePrefix(addr.String())
			if err != nil || prefix.Bits() == 0 {
				continue
			}
			ip := prefix.Addr()
			// Scoped IPv6 link-local addresses need an interface zone and are
			// deliberately not advertised by this minimal direct-IP transport.
			if ip.IsUnspecified() || ip.IsMulticast() || (ip.Is6() && ip.IsLinkLocalUnicast()) {
				continue
			}
			g.prefixes = append(g.prefixes, prefix.Masked())
			if ip.Is4() && iface.Flags&net.FlagBroadcast != 0 && iface.Flags&net.FlagLoopback == 0 {
				g.broadcastPrefixes = append(g.broadcastPrefixes, prefix.Masked())
			}
			family := "ip6"
			if ip.Is4() {
				family = "ip4"
			}
			for _, transport := range []string{"udp/0/quic-v1", "tcp/0"} {
				a, err := ma.NewMultiaddr(fmt.Sprintf("/%s/%s/%s", family, ip, transport))
				if err != nil {
					return nil, nil, err
				}
				listen = append(listen, a)
			}
		}
	}
	if len(listen) == 0 {
		return nil, nil, i18n.Errorf("transport.errorLinksNoUsableLocalInterface")
	}
	return g, listen, nil
}

func (g *lanGater) permits(addr ma.Multiaddr) bool {
	if addr == nil {
		return false
	}
	parts := ma.Split(addr)
	if len(parts) != 2 && len(parts) != 3 {
		return false
	}
	first := parts[0]
	if first.Protocol().Code != ma.P_IP4 && first.Protocol().Code != ma.P_IP6 {
		return false
	}
	ip, err := netip.ParseAddr(first.Value())
	if err != nil || ip.IsUnspecified() || ip.IsMulticast() || ip.Is4In6() {
		return false
	}
	protocols := addr.Protocols()
	if len(parts) == 2 {
		if protocols[1].Code != ma.P_TCP {
			return false
		}
	} else if protocols[1].Code != ma.P_UDP || protocols[2].Code != ma.P_QUIC_V1 {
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

func (g *lanGater) InterceptPeerDial(peer.ID) bool { return true }
func (g *lanGater) InterceptAddrDial(id peer.ID, addr ma.Multiaddr) bool {
	permitted := g.permits(addr) && g.ordinaryLANAllowed()
	if !permitted {
		_, err := g.authorization(id, addr)
		permitted = err == nil
	}
	if !permitted {
		g.mu.Lock()
		g.deniedDials++
		g.mu.Unlock()
		return false
	}
	return true
}

// reserveDial is called only immediately before transport I/O. libp2p also
// invokes InterceptAddrDial for candidate filtering and CanDial, potentially
// repeatedly before coalescing concurrent peer dials; those checks cannot spend
// the actual dial budget. Waiting consumes the existing dial context, not a
// retry or an unowned goroutine.
func (g *lanGater) reserveDial(ctx context.Context, addr ma.Multiaddr, introduced ...dialProvenance) error {
	permitted := func() bool {
		if len(introduced) == 1 {
			return g.introducedRoute(introduced[0], addr)
		}
		return g.permitsRoute(addr)
	}
	if !permitted() {
		return errLANOnly
	}
	for {
		if !permitted() {
			return ErrDialPolicy
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		g.mu.Lock()
		now := time.Now()
		if now.Sub(g.window) >= time.Second {
			g.window, g.dials = now, 0
		}
		if g.dials < policy.LANAttemptsPerSecond {
			g.dials++
			g.allowedDials++
			g.mu.Unlock()
			return nil
		}
		wait := time.Until(g.window.Add(time.Second))
		g.mu.Unlock()
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}
func (g *lanGater) InterceptAccept(c network.ConnMultiaddrs) bool {
	if circuit, ok := c.(interface{ allowCircuitAccept() bool }); ok {
		return circuit.allowCircuitAccept() && g.permitsRoute(c.RemoteMultiaddr(), c.LocalMultiaddr())
	}
	if g.permits(c.RemoteMultiaddr()) {
		return g.permitsRoute(c.RemoteMultiaddr(), c.LocalMultiaddr())
	}
	endpoint, _, valid := policy.DirectEndpoint(c.RemoteMultiaddr())
	local, _, localValid := policy.DirectEndpoint(c.LocalMultiaddr())
	return valid && localValid && g.incomingIPOn(endpoint.Addr(), local.Addr())
}
func (g *lanGater) InterceptSecured(direction network.Direction, id peer.ID, c network.ConnMultiaddrs) bool {
	if circuit, ok := c.(interface {
		allowCircuitPeer(network.Direction, peer.ID) bool
	}); ok {
		return circuit.allowCircuitPeer(direction, id)
	}
	return g.connectionAllowed(id, c.RemoteMultiaddr(), c.LocalMultiaddr())
}
func (g *lanGater) InterceptUpgraded(c network.Conn) (bool, control.DisconnectReason) {
	return g.connectionAllowed(c.RemotePeer(), c.RemoteMultiaddr(), c.LocalMultiaddr()), 0
}

// libp2p resolves DNS before InterceptAddrDial. Refuse it here as well so
// hostile Identify/mDNS addresses cannot cause even an external DNS lookup.
func (*lanGater) ResolveDNSAddr(context.Context, peer.ID, ma.Multiaddr, int, int) ([]ma.Multiaddr, error) {
	return nil, errLANOnly
}
func (*lanGater) ResolveDNSComponent(context.Context, ma.Multiaddr, int) ([]ma.Multiaddr, error) {
	return nil, errLANOnly
}
