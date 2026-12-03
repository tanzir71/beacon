//go:build windows

package internet

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"strconv"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/tanzir71/beacon/internal/links/policy"
)

type windowsDNSAdapter struct {
	up, gateway bool
	addresses   []netip.Addr
}

// GetAdaptersAddresses reads OS configuration only. Never call the Windows DNS
// query API: it would perform socket I/O outside the owned DNS guard.
func configuredResolvers(ctx context.Context, _ string) ([]netip.AddrPort, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	limits := policy.Internet()
	buffer := make([]byte, limits.DNSConfigBytes)
	var first *windows.IpAdapterAddresses
	for attempt := 0; attempt < limits.DNSConfigAttempts; attempt++ {
		size := uint32(len(buffer))                                       // #nosec G115 -- fixed 64 KiB policy ceiling.
		first = (*windows.IpAdapterAddresses)(unsafe.Pointer(&buffer[0])) // #nosec G103 -- OS ABI output points into this owned, bounded 64 KiB buffer, as in Go's adapter reader.
		flags := uint32(windows.GAA_FLAG_SKIP_UNICAST | windows.GAA_FLAG_SKIP_ANYCAST | windows.GAA_FLAG_SKIP_MULTICAST | windows.GAA_FLAG_SKIP_FRIENDLY_NAME | windows.GAA_FLAG_INCLUDE_GATEWAYS)
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, flags, 0, first, &size)
		if err == nil {
			break
		}
		if errors.Is(err, windows.ERROR_NO_DATA) {
			return nil, ErrAdmission
		}
		if !errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) || uint64(size) > uint64(len(buffer)) || attempt+1 == limits.DNSConfigAttempts {
			return nil, err
		}
	}
	var adapters []windowsDNSAdapter
	for current := first; current != nil; current = current.Next {
		if len(adapters) >= limits.DNSAdapters {
			return nil, ErrAdmission
		}
		adapter := windowsDNSAdapter{up: current.OperStatus == windows.IfOperStatusUp, gateway: current.FirstGatewayAddress != nil}
		if adapter.up && adapter.gateway {
			nodes := 0
			for dns := current.FirstDnsServerAddress; dns != nil; dns = dns.Next {
				nodes++
				if nodes > limits.DNSAdapters {
					return nil, ErrAdmission
				}
				if dns.Address.Sockaddr == nil {
					continue
				}
				sockaddr, err := dns.Address.Sockaddr.Sockaddr()
				if err != nil {
					return nil, err
				}
				var address netip.Addr
				switch value := sockaddr.(type) {
				case *syscall.SockaddrInet4:
					address = netip.AddrFrom4(value.Addr)
				case *syscall.SockaddrInet6:
					address = netip.AddrFrom16(value.Addr)
					if address.IsLinkLocalUnicast() {
						zone := value.ZoneId
						if zone == 0 {
							zone = current.Ipv6IfIndex
						}
						if zone == 0 {
							continue
						}
						address = address.WithZone(strconv.FormatUint(uint64(zone), 10))
					}
				default:
					continue
				}
				adapter.addresses = append(adapter.addresses, address)
			}
		}
		adapters = append(adapters, adapter)
	}
	return windowsResolvers(adapters)
}

func windowsResolvers(adapters []windowsDNSAdapter) ([]netip.AddrPort, error) {
	limits := policy.Internet()
	if len(adapters) > limits.DNSAdapters {
		return nil, ErrAdmission
	}
	var servers []netip.AddrPort
	for _, adapter := range adapters {
		if !adapter.up || !adapter.gateway {
			continue
		}
		if len(adapter.addresses) > limits.DNSAdapters {
			return nil, ErrAdmission
		}
		for _, address := range adapter.addresses {
			address = address.Unmap()
			if !address.IsValid() || !address.IsGlobalUnicast() && !address.IsLoopback() && !address.IsLinkLocalUnicast() {
				continue
			}
			if address.Zone() != "" && !address.IsLinkLocalUnicast() {
				continue
			}
			if address.Is6() {
				prefix := address.As16()
				// Ignore deprecated IPv6 site-local placeholder DNS settings.
				if prefix[0] == 0xfe && prefix[1]&0xc0 == 0xc0 {
					continue
				}
			}
			server := netip.AddrPortFrom(address, 53)
			if !slices.Contains(servers, server) && len(servers) < limits.DNSServers {
				servers = append(servers, server)
			}
		}
	}
	if len(servers) == 0 {
		return nil, ErrAdmission
	}
	return servers, nil
}
