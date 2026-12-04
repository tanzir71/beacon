package links

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/transport"
	"github.com/libp2p/go-libp2p/p2p/transport/tcp"
	ma "github.com/multiformats/go-multiaddr"
	manet "github.com/multiformats/go-multiaddr/net"
	"github.com/tanzir71/beacon/internal/links/policy"
)

type peerTCPDialer struct {
	g       *lanGater
	address ma.Multiaddr
}

func (g *lanGater) tcpDialerForAddress(address ma.Multiaddr) (tcp.ContextDialer, error) {
	_, protocol, valid := policy.DirectEndpoint(address)
	if !valid || protocol != ma.P_TCP {
		return nil, ErrNoIntroduction
	}
	return &peerTCPDialer{g: g, address: address}, nil
}

func (d *peerTCPDialer) DialContext(ctx context.Context, family, target string) (net.Conn, error) {
	expected, _, valid := policy.DirectEndpoint(d.address)
	actual, err := netip.ParseAddrPort(target)
	familyMatches := family == "tcp" || family == "tcp4" && expected.Addr().Is4() || family == "tcp6" && expected.Addr().Is6()
	if !valid || err != nil || expected != actual || !familyMatches {
		return nil, ErrNoIntroduction
	}
	if d.g.permits(d.address) {
		return d.dialNative(ctx, family, target, nil)
	}
	session, ok := ctx.Value(peerDialKey{}).(*peerDialSession)
	if !ok || session.g != d.g || session.key != (peerSocketKey{expected, ma.P_TCP}) {
		return nil, ErrNoIntroduction
	}
	source, err := session.authorize(ctx)
	if err != nil {
		return nil, err
	}
	operation, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(source.ctx, cancel)
	defer func() { stop(); cancel() }()
	if err := session.check(); err != nil {
		return nil, err
	}
	native, err := d.dialNative(operation, family, target, session.check)
	if err != nil {
		return nil, err
	}
	// The SDK sets native keepalive/linger options before invoking Upgrade.
	// Its multiaddr wrapper hides optional methods on an arbitrary net.Conn,
	// so retain the native socket until that boundary. No protocol bytes are
	// read or written by the TCP transport before Upgrade.
	return native, nil
}

type peerTCPUpgrader struct {
	transport.Upgrader
	g *lanGater
}

func (u *peerTCPUpgrader) Upgrade(ctx context.Context, t transport.Transport, conn manet.Conn, direction network.Direction, id peer.ID, resources network.ConnManagementScope) (transport.CapableConn, error) {
	if u.g.permits(conn.RemoteMultiaddr()) {
		return u.Upgrader.Upgrade(ctx, t, conn, direction, id, resources)
	}
	session, ok := ctx.Value(peerDialKey{}).(*peerDialSession)
	endpoint, protocol, valid := policy.DirectEndpoint(conn.RemoteMultiaddr())
	if !ok || session.g != u.g || session.id != id || !valid || session.key != (peerSocketKey{endpoint, protocol}) || session.check() != nil {
		_ = conn.Close()
		return nil, ErrNoIntroduction
	}
	source := session.source.Load()
	if source == nil {
		_ = conn.Close()
		return nil, ErrNoIntroduction
	}
	guard, err := newPeerTCPConn(source.ctx, conn, u.g.traffic, session.established.Load, session.check)
	if err != nil {
		return nil, err
	}
	guard.active = source.siteTraffic.take
	return u.Upgrader.Upgrade(ctx, t, &peerTCPMaConn{peerTCPConn: guard, addresses: conn}, direction, id, resources)
}

func (u *peerTCPUpgrader) UpgradeListener(t transport.Transport, listener manet.Listener) transport.Listener {
	return u.UpgradeGatedMaListener(t, u.GateMaListener(listener))
}

func (u *peerTCPUpgrader) UpgradeGatedMaListener(t transport.Transport, listener transport.GatedMaListener) transport.Listener {
	guarded := &peerTCPGatedListener{GatedMaListener: listener, g: u.g}
	return &peerTCPListener{Listener: u.Upgrader.UpgradeGatedMaListener(t, guarded), g: u.g}
}

type peerTCPGatedListener struct {
	transport.GatedMaListener
	g *lanGater
}

type acceptedPeerTCP struct {
	guard       *peerTCPConn
	source      atomic.Pointer[peerSocketSource]
	established atomic.Bool
	startup     func()
	once        sync.Once
}

func (s *acceptedPeerTCP) finishStartup() { s.once.Do(s.startup) }

type peerTCPMaConn struct {
	*peerTCPConn
	addresses network.ConnMultiaddrs
}

func (c *peerTCPMaConn) LocalMultiaddr() ma.Multiaddr  { return c.addresses.LocalMultiaddr() }
func (c *peerTCPMaConn) RemoteMultiaddr() ma.Multiaddr { return c.addresses.RemoteMultiaddr() }

func tcpConnectionKey(c network.ConnMultiaddrs) string {
	return c.LocalMultiaddr().String() + "|" + c.RemoteMultiaddr().String()
}

func (l *peerTCPGatedListener) Accept() (manet.Conn, network.ConnManagementScope, error) {
	for {
		conn, resources, err := l.GatedMaListener.Accept()
		if err != nil || l.g.permits(conn.RemoteMultiaddr()) {
			return conn, resources, err
		}
		endpoint, _, valid := policy.DirectEndpoint(conn.RemoteMultiaddr())
		local, _, localValid := policy.DirectEndpoint(conn.LocalMultiaddr())
		if !valid || !localValid || !l.g.incomingIPOn(endpoint.Addr(), local.Addr()) {
			_ = conn.Close()
			resources.Done()
			continue
		}
		finish, available := l.g.traffic.BeginHandshake()
		if !available {
			_ = conn.Close()
			resources.Done()
			continue
		}
		accepted := &acceptedPeerTCP{startup: finish}
		key := tcpConnectionKey(conn)
		check := func() error {
			if source := accepted.source.Load(); source != nil {
				if !l.g.packetSourceAllowed(source) {
					return ErrDialPolicy
				}
				return nil
			}
			if !l.g.incomingIPOn(endpoint.Addr(), local.Addr()) {
				return ErrNoIntroduction
			}
			return nil
		}
		closed := func() {
			accepted.finishStartup()
			l.g.mu.Lock()
			if l.g.acceptedTCP[key] == accepted {
				delete(l.g.acceptedTCP, key)
			}
			l.g.mu.Unlock()
		}
		lifetime := l.g.lifetime
		if l.g.publicLighthouse() {
			lifetime = l.g.publicContext
		} else if callback := l.g.callbackForIP(endpoint.Addr()); callback != nil {
			lifetime = callback.ctx
		}
		guard, err := newPeerTCPConn(lifetime, conn, l.g.traffic, accepted.established.Load, check, closed)
		if err != nil {
			accepted.finishStartup()
			resources.Done()
			continue
		}
		accepted.guard = guard
		guard.active = func(size int) (func(int), bool, <-chan struct{}) {
			if source := accepted.source.Load(); source != nil {
				return source.siteTraffic.take(size)
			}
			return nil, false, nil
		}
		l.g.mu.Lock()
		if l.g.acceptedTCP == nil {
			l.g.acceptedTCP = make(map[string]*acceptedPeerTCP)
		}
		if guard.ctx.Err() != nil || len(l.g.acceptedTCP) >= l.g.connectionCapacity()+maxRequests {
			l.g.mu.Unlock()
			_ = guard.Close()
			resources.Done()
			continue
		}
		l.g.acceptedTCP[key] = accepted
		l.g.mu.Unlock()
		return &peerTCPMaConn{peerTCPConn: guard, addresses: conn}, resources, nil
	}
}

type peerTCPListener struct {
	transport.Listener
	g *lanGater
}

func (l *peerTCPListener) Accept() (transport.CapableConn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil || l.g.permits(conn.RemoteMultiaddr()) {
			return conn, err
		}
		key := tcpConnectionKey(conn)
		l.g.mu.Lock()
		accepted := l.g.acceptedTCP[key]
		l.g.mu.Unlock()
		source := l.g.incomingConnectionContext(conn.RemotePeer(), conn.RemoteMultiaddr())
		if accepted == nil || source == nil || !l.g.incomingLocalAllowed(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr()) {
			_ = conn.Close()
			continue
		}
		owned, cancel := context.WithCancel(source)
		socketSource := l.g.incomingSocketSource(owned, cancel, conn)
		accepted.source.Store(socketSource)
		l.g.handoffPersonalSource(socketSource)
		accepted.established.Store(true)
		accepted.finishStartup()
		bound, err := bindSourceConnection(owned, conn, func() { cancel(); accepted.guard.cancel() })
		if err != nil {
			continue
		}
		return bound, nil
	}
}
