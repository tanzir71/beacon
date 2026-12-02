package policy

import (
	"net/netip"
	"strconv"

	ma "github.com/multiformats/go-multiaddr"
)

// DirectEndpoint accepts only numeric TCP or QUIC-v1 socket addresses. It does
// not resolve, dial, classify network scope or grant source authority.
func DirectEndpoint(address ma.Multiaddr) (netip.AddrPort, int, bool) {
	if address == nil {
		return netip.AddrPort{}, 0, false
	}
	parts := ma.Split(address)
	if len(parts) != 2 && len(parts) != 3 || parts[0].Protocol().Code != ma.P_IP4 && parts[0].Protocol().Code != ma.P_IP6 {
		return netip.AddrPort{}, 0, false
	}
	ip, err := netip.ParseAddr(parts[0].Value())
	if err != nil || ip.Zone() != "" || ip.Is4In6() || ip.IsUnspecified() || ip.IsMulticast() {
		return netip.AddrPort{}, 0, false
	}
	protocols := address.Protocols()
	protocol := ma.P_TCP
	if len(parts) == 2 && protocols[1].Code != ma.P_TCP || len(parts) == 3 && (protocols[1].Code != ma.P_UDP || protocols[2].Code != ma.P_QUIC_V1) {
		return netip.AddrPort{}, 0, false
	}
	if len(parts) == 3 {
		protocol = ma.P_QUIC_V1
	}
	port, err := strconv.ParseUint(parts[1].Value(), 10, 16)
	if err != nil || port == 0 {
		return netip.AddrPort{}, 0, false
	}
	return netip.AddrPortFrom(ip, uint16(port)), protocol, true
}
