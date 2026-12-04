package discovery

import (
	"net"
	"net/netip"

	"github.com/libp2p/go-netroute"

	"github.com/tanzir71/beacon/internal/i18n"
)

// ProbeLANIP selects the primary private IPv4 from the host's current network
// surface. Native route-table inspection opens no IP socket or probe target.
func ProbeLANIP() (netip.Addr, error) {
	defaultAddress := defaultRouteAddress()
	interfaces, err := net.Interfaces()
	if err != nil {
		return netip.Addr{}, i18n.Errorf("discovery.errorListNetworkInterfaces", err)
	}
	adapters := make([]Adapter, 0, len(interfaces))
	for _, iface := range interfaces {
		addresses, err := iface.Addrs()
		if err != nil {
			continue
		}
		adapter := Adapter{
			Name:     iface.Name,
			Up:       iface.Flags&net.FlagUp != 0,
			Loopback: iface.Flags&net.FlagLoopback != 0,
		}
		for _, raw := range addresses {
			prefix, err := netip.ParsePrefix(raw.String())
			if err != nil {
				continue
			}
			address := prefix.Addr().Unmap()
			adapter.Addresses = append(adapter.Addresses, address)
			if defaultAddress.IsValid() && address == defaultAddress {
				adapter.DefaultRoute = true
			}
		}
		adapters = append(adapters, adapter)
	}
	address, found := SelectLANIP(adapters)
	if !found {
		return netip.Addr{}, nil
	}
	return address, nil
}

func defaultRouteAddress() netip.Addr {
	routes, err := netroute.New()
	if err != nil {
		return netip.Addr{}
	}
	_, _, source, err := routes.Route(net.IPv4zero)
	if err != nil {
		return netip.Addr{}
	}
	address, valid := netip.AddrFromSlice(source)
	if !valid {
		return netip.Addr{}
	}
	return address.Unmap()
}
