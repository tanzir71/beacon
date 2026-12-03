package phone

import (
	"net"
	"net/http"
	"net/netip"
	"strconv"
)

// LANScope uses the actual listener and current local interface addresses. It
// performs no dial, DNS query, address-space probe or trust of proxy headers.
type LANScope struct {
	Port      int
	Bound     netip.Addr
	Preferred func() netip.Addr
}

func (scope LANScope) Origin() (string, error) {
	ip := scope.Bound.Unmap()
	if !ip.IsValid() || ip.IsUnspecified() {
		if scope.Preferred == nil {
			return "", ErrLAN
		}
		ip = scope.Preferred().Unmap()
	}
	if scope.Port < 1 || scope.Port > 65535 || ip.IsLoopback() || !ip.IsGlobalUnicast() || ip.Zone() != "" || !ownedPrefix(ip, func(netip.Prefix) bool { return true }) {
		return "", ErrLAN
	}
	return "http://" + net.JoinHostPort(ip.String(), strconv.Itoa(scope.Port)), nil
}

func (scope LANScope) Allows(request *http.Request) bool {
	for _, key := range []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "X-Real-IP"} {
		if len(request.Header.Values(key)) != 0 {
			return false
		}
	}
	host, port, err := net.SplitHostPort(request.Host)
	if err != nil {
		host = request.Host
		port = "80"
		if request.TLS != nil {
			port = "443"
		}
	}
	value, err := strconv.Atoi(port)
	if err != nil || value != scope.Port {
		return false
	}
	local, err := netip.ParseAddr(host)
	if err != nil || local.Zone() != "" {
		return false
	}
	local = local.Unmap()
	if scope.Bound.IsValid() && !scope.Bound.IsUnspecified() && scope.Bound.Unmap() != local {
		return false
	}
	remote, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil {
		return false
	}
	peer, err := netip.ParseAddr(remote)
	if err != nil || peer.Zone() != "" {
		return false
	}
	peer = peer.Unmap()
	if local.IsLoopback() {
		return peer.IsLoopback()
	}
	if !local.IsGlobalUnicast() || !peer.IsGlobalUnicast() && !peer.IsLoopback() {
		return false
	}
	return ownedPrefix(local, func(prefix netip.Prefix) bool { return peer.IsLoopback() || prefix.Contains(peer) })
}

func ownedPrefix(ip netip.Addr, accept func(netip.Prefix) bool) bool {
	interfaces, err := net.Interfaces()
	if err != nil {
		return false
	}
	for _, device := range interfaces {
		if device.Flags&net.FlagUp == 0 || device.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		addresses, err := device.Addrs()
		if err != nil {
			continue
		}
		for _, address := range addresses {
			prefix, err := netip.ParsePrefix(address.String())
			if err == nil && prefix.Bits() > 0 && prefix.Addr().Unmap() == ip && accept(prefix.Masked()) {
				return true
			}
		}
	}
	return false
}
