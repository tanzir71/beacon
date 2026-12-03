package links

import (
	"context"
	"io"
	"net/netip"
	"sort"
	"time"

	"github.com/libp2p/go-libp2p/core/connmgr"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/pnet"
	"github.com/libp2p/go-libp2p/core/transport"
	quic "github.com/libp2p/go-libp2p/p2p/transport/quic"
	"github.com/libp2p/go-libp2p/p2p/transport/quicreuse"
	"github.com/libp2p/go-libp2p/p2p/transport/tcp"
	"github.com/libp2p/go-libp2p/p2p/transport/tcpreuse"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/policy"
)

// Only the direct-IP TCP and QUIC transports are wrapped. Neither implements
// Resolver/SkipResolver; DNS remains refused by the host's policy resolver.
type dialLimitedTransport struct {
	transport.Transport
	gater *lanGater
}

func (t *dialLimitedTransport) Dial(ctx context.Context, addr ma.Multiaddr, id peer.ID) (transport.CapableConn, error) {
	return t.DialWithUpdates(ctx, addr, id, nil)
}

func (t *dialLimitedTransport) DialWithUpdates(ctx context.Context, addr ma.Multiaddr, id peer.ID, updates chan<- transport.DialUpdate) (transport.CapableConn, error) {
	if addr == nil {
		return nil, ErrNoIntroduction
	}
	lease, err := t.gater.authorization(id, addr)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(lease.ctx, cancel)
	defer func() { stop(); cancel() }()
	if !lease.expires.IsZero() {
		var expire context.CancelFunc
		ctx, expire = context.WithDeadline(ctx, lease.expires)
		defer expire()
	}
	finish, err := t.gater.beginDial(ctx, id)
	if err != nil {
		return nil, err
	}
	defer finish()
	if current, err := t.gater.authorization(id, addr); err != nil {
		return nil, err
	} else if current != lease {
		return nil, ErrNoIntroduction
	}
	if err := t.gater.reserveDial(ctx, addr, lease.proof); err != nil {
		return nil, err
	}
	current, err := t.gater.authorization(id, addr)
	if err != nil {
		return nil, err
	}
	if current != lease {
		return nil, ErrNoIntroduction
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var source context.Context
	var cancelSource context.CancelFunc
	var session *peerDialSession
	stopPending := func() bool { return true }
	handedOff := false
	if !t.gater.permits(addr) {
		session, err = t.gater.registerPeerDial(ctx, id, addr, lease)
		if err != nil {
			return nil, err
		}
		defer func() {
			if !handedOff {
				session.release()
			}
		}()
		ctx = context.WithValue(ctx, peerDialKey{}, session)
		if session.pending != nil {
			stopPending = context.AfterFunc(session.pending.ctx, cancel)
			defer func() { stopPending() }()
		}
		stopSession := context.AfterFunc(session.ctx, cancel)
		defer stopSession()
	} else if lease.receipt != nil {
		if restrictedRole(lease.proof) {
			session, err = t.gater.registerPeerDial(ctx, id, addr, lease)
			if err != nil {
				return nil, err
			}
			defer func() {
				if !handedOff {
					session.release()
				}
			}()
		}
		lifetime := t.gater.lifetime
		if lifetime == nil {
			lifetime = lease.ctx
		}
		source, cancelSource, err = lease.receipt.AuthorizeAddressFor(ctx, lifetime, addr.String(), t.gater.sourceNow())
		if err != nil {
			return nil, err
		}
		if session != nil {
			session.source.Store(&peerSocketSource{ctx: source, cancel: cancelSource, restricted: true})
		}
		stopSource := context.AfterFunc(source, cancel)
		defer stopSource()
	}
	t.gater.mu.Lock()
	if lease.proof.Source == dialSignedRecord || lease.proof.Source == dialApprovedSeed {
		delete(lease.addresses, addr.String())
	}
	switch lease.proof.Source {
	case dialSignedRecord:
		t.gater.sourceCounts.SignedRecord++
	case dialApprovedSeed:
		t.gater.sourceCounts.ApprovedSeed++
	case dialExplicit:
		t.gater.sourceCounts.Explicit++
	case dialLANDiscovery:
		t.gater.sourceCounts.LANDiscovery++
	}
	t.gater.mu.Unlock()
	ctx = context.WithValue(ctx, provenanceKey{}, lease.proof)
	var conn transport.CapableConn
	if updater, ok := t.Transport.(transport.DialUpdater); ok {
		conn, err = updater.DialWithUpdates(ctx, addr, id, updates)
	} else {
		conn, err = t.Transport.Dial(ctx, addr, id)
	}
	if session != nil {
		if err != nil {
			session.recordReachFailure(err, false)
			if conn != nil {
				_ = conn.Close()
			}
			return nil, err
		}
		admitted := session.source.Load()
		if admitted == nil {
			_ = conn.Close()
			return nil, ErrNoIntroduction
		}
		if session.pending != nil {
			local, _, valid := policy.DirectEndpoint(conn.LocalMultiaddr())
			if session.check() != nil || !valid || local.Addr() != session.pending.localIP {
				_ = conn.Close()
				return nil, ErrDialPolicy
			}
		}
		session.established.Store(true)
		admitted.native.Store(&nativeConnection{public: lease.proof.PublicKey, id: id, address: addr, conn: conn})
		stopPending()
		session.pending.close()
		session.finishStartup()
		bound, err := bindSourceConnection(admitted.ctx, conn, session.cancel, session.release)
		handedOff = err == nil
		return bound, err
	}
	if source == nil {
		return conn, err
	}
	if err != nil || conn == nil {
		cancelSource()
		return conn, err
	}
	return bindSourceConnection(source, conn, cancelSource)
}

func (t *dialLimitedTransport) Close() error {
	if closer, ok := t.Transport.(io.Closer); ok {
		return closer.Close()
	}
	return nil
}

func (t *dialLimitedTransport) Listen(address ma.Multiaddr) (transport.Listener, error) {
	listener, err := t.Transport.Listen(address)
	if err != nil || t.gater.allowWAN == nil && t.gater.allowMailbox == nil && !t.gater.lighthouse.Enabled() {
		return listener, err
	}
	if _, err := address.ValueForProtocol(ma.P_QUIC_V1); err == nil {
		return &peerQUICListener{Listener: listener, g: t.gater}, nil
	}
	return listener, nil
}

func (g *lanGater) tcpTransport(upgrader transport.Upgrader, rm network.ResourceManager, shared *tcpreuse.ConnMgr) (transport.Transport, error) {
	var options []tcp.Option
	if g.allowWAN != nil || g.allowMailbox != nil || g.lighthouse.Enabled() {
		upgrader = &peerTCPUpgrader{Upgrader: upgrader, g: g}
		options = append(options, tcp.WithDialerForAddr(g.tcpDialerForAddress))
	}
	t, err := tcp.NewTCPTransport(upgrader, rm, shared, options...)
	if err != nil {
		return nil, err
	}
	return &dialLimitedTransport{Transport: t, gater: g}, nil
}

func (g *lanGater) quicTransport(key crypto.PrivKey, reuse *quicreuse.ConnManager, psk pnet.PSK, cg connmgr.ConnectionGater, rm network.ResourceManager) (transport.Transport, error) {
	t, err := quic.NewTransport(key, reuse, psk, cg, rm)
	if err != nil {
		return nil, err
	}
	return &dialLimitedTransport{Transport: t, gater: g}, nil
}

func (g *lanGater) rankAddresses(addrs []ma.Multiaddr) []network.AddrDelay {
	return rankIntroducedAddresses(addrs, g.permits)
}

func rankIntroducedAddresses(addrs []ma.Multiaddr, onLink func(ma.Multiaddr) bool) []network.AddrDelay {
	category := func(addr ma.Multiaddr) int {
		if _, err := addr.ValueForProtocol(ma.P_CIRCUIT); err == nil {
			return 3
		}
		if onLink(addr) {
			return 0
		}
		first, _ := ma.SplitFirst(addr)
		ip, _ := netip.ParseAddr(first.Value())
		if ip.Is6() {
			return 1
		}
		return 2
	}
	score := func(addr ma.Multiaddr) int {
		first, _ := ma.SplitFirst(addr)
		ip, _ := netip.ParseAddr(first.Value())
		n := category(addr) * 16
		if !ip.IsLoopback() {
			n += 4
		}
		if _, err := addr.ValueForProtocol(ma.P_QUIC_V1); err != nil {
			n += 2
		}
		if ip.Is4() {
			n++
		}
		return n
	}
	sort.Slice(addrs, func(i, j int) bool {
		a, b := score(addrs[i]), score(addrs[j])
		if a != b {
			return a < b
		}
		return addrs[i].String() < addrs[j].String()
	})
	// A third stalled direct address otherwise pushes the first circuit beyond
	// the ten-second signed admission window. Reserve its place before trimming
	// the bounded address set, with at most two direct attempts before it.
	for i, address := range addrs {
		if category(address) != 3 {
			continue
		}
		if i > 2 {
			if category(addrs[0]) == 0 {
				// Preserve a direct IPv6 attempt even on a multihomed LAN host.
				for j := 1; j < i; j++ {
					if category(addrs[j]) == 1 {
						preferred := addrs[j]
						copy(addrs[2:j+1], addrs[1:j])
						addrs[1] = preferred
						break
					}
				}
			}
			copy(addrs[3:i+1], addrs[2:i])
			addrs[2] = address
		}
		break
	}
	if len(addrs) > maxAddresses {
		addrs = addrs[:maxAddresses]
	}
	ranked := make([]network.AddrDelay, len(addrs))
	for i, addr := range addrs {
		// The default ranker races many interfaces at 30ms intervals, which
		// exhausts our unchanged two-connection per-peer cap before fallback.
		// Swarm advances immediately when a candidate fails early; a stalled
		// candidate gets only the existing three-second dial timeout. A known
		// circuit starts by 6.002 seconds, leaving its own unchanged dial timeout
		// inside the existing ten-second admission/operation window.
		ranked[i] = network.AddrDelay{Addr: addr, Delay: time.Duration(i) * (connectionDialTimeout + time.Millisecond)}
	}
	return ranked
}
