package links

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"syscall"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/p2p/transport/tcpreuse"
	"github.com/libp2p/go-netroute"
	"github.com/libp2p/go-reuseport"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/policy"
)

// The native network owns this source. No advertisement, Identify hint, remote
// record or received address can add a local port to its listening snapshot.
type tcpListenerSource struct{ network network.Network }

func (g *lanGater) tcpLocalAddress(remote netip.Addr) *net.TCPAddr {
	source := g.tcpListeners.Load()
	if source == nil || !tcpreuse.ReuseportIsAvailable() {
		return nil
	}
	var candidates []netip.AddrPort
	for _, address := range source.network.ListenAddresses() {
		endpoint, protocol, valid := policy.DirectEndpoint(address)
		if valid && protocol == ma.P_TCP && endpoint.Addr().Is4() == remote.Is4() && endpoint.Addr().IsLoopback() == remote.IsLoopback() {
			candidates = append(candidates, endpoint)
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	var preferred netip.Addr
	if !remote.IsLoopback() {
		// This is the SDK's existing kernel routing-table reader. It opens no
		// probe connection, performs no DNS lookup and does not change a route.
		router, err := netroute.New()
		if err != nil {
			return nil
		}
		_, _, ip, err := router.Route(net.IP(remote.AsSlice()))
		if err != nil {
			return nil
		}
		if address, valid := netip.AddrFromSlice(ip); valid {
			preferred = address.Unmap()
		}
		if !preferred.IsValid() {
			return nil
		}
	}
	var chosen netip.AddrPort
	for _, endpoint := range candidates {
		if !remote.IsLoopback() && endpoint.Addr() != preferred {
			continue
		}
		if !chosen.IsValid() || endpoint.Compare(chosen) < 0 {
			chosen = endpoint
		}
	}
	if !chosen.IsValid() {
		return nil
	}
	return &net.TCPAddr{IP: net.IP(chosen.Addr().AsSlice()), Port: int(chosen.Port())}
}

type tcpReuseControlError struct{ error }

func (e *tcpReuseControlError) Unwrap() error { return e.error }

func (d *peerTCPDialer) dialNative(ctx context.Context, family, target string, check func() error) (net.Conn, error) {
	current := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !d.g.permitsRoute(d.address) {
			return ErrDialPolicy
		}
		if check != nil {
			return check()
		}
		return nil
	}
	if err := current(); err != nil {
		return nil, err
	}
	endpoint, _, _ := policy.DirectEndpoint(d.address)
	native := &net.Dialer{KeepAlive: -1}
	if local := d.g.tcpLocalAddress(endpoint.Addr()); local != nil {
		native.LocalAddr = local
		native.Control = func(family, target string, raw syscall.RawConn) error {
			if err := reuseport.Control(family, target, raw); err != nil {
				return &tcpReuseControlError{err}
			}
			return nil
		}
	}
	var required net.IP
	if session, ok := ctx.Value(peerDialKey{}).(*peerDialSession); ok && session.pending != nil {
		required = net.IP(session.pending.localIP.AsSlice())
		if native.LocalAddr == nil || !native.LocalAddr.(*net.TCPAddr).IP.Equal(required) {
			native.LocalAddr, native.Control = &net.TCPAddr{IP: required}, nil
		}
	}
	// Reading the routing table cannot extend the operation or retain source
	// authority that was withdrawn while the local snapshot was obtained.
	if err := current(); err != nil {
		return nil, err
	}
	recordFailure := func(err error) {
		var control *tcpReuseControlError
		var call *os.SyscallError
		if errors.As(err, &control) || errors.As(err, &call) && call.Syscall == "bind" {
			return
		}
		if session, ok := ctx.Value(peerDialKey{}).(*peerDialSession); ok && session.g == d.g && session.address.Equal(d.address) {
			session.recordReachFailure(err, true)
		}
	}
	conn, err := native.DialContext(ctx, family, target)
	if err == nil || native.LocalAddr == nil || ctx.Err() != nil {
		recordFailure(err)
		return conn, err
	}
	// Only pre-connect bind/control failure may use an ephemeral local port.
	// A refusal, timeout or other connect error must never cause a hidden second
	// WAN attempt. The destination, operation, admission and source stay exact.
	var control *tcpReuseControlError
	var call *os.SyscallError
	beforeConnect := errors.As(err, &control) || errors.As(err, &call) && call.Syscall == "bind"
	if !beforeConnect {
		recordFailure(err)
		return conn, err
	}
	if err := current(); err != nil {
		return nil, err
	}
	native.LocalAddr, native.Control = nil, nil
	if required != nil {
		native.LocalAddr = &net.TCPAddr{IP: required}
	}
	conn, err = native.DialContext(ctx, family, target)
	recordFailure(err)
	return conn, err
}
