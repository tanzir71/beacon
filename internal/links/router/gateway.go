package router

import (
	"context"
	"net"
	"net/netip"
	"time"

	"github.com/libp2p/go-netroute"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/policy"
)

const (
	MaxMappings      = 4
	LeaseDuration    = time.Minute
	OperationTimeout = 2 * time.Second
	DiscoveryTimeout = 8 * time.Second
)

type Lease struct {
	Protocol  string
	Internal  uint16
	External  netip.AddrPort
	Expires   time.Time
	Confirmed bool
	owner     *leaseOwner
}

type leaseOwner struct{ reserved byte }

// Gateway controls one local device. Even an uncertain Add result retains its
// attempted lease so the owner can remove it after cancellation or failure.
type Gateway interface {
	LocalIP() netip.Addr
	Add(context.Context, string, uint16, Lease) (Lease, error)
	Remove(context.Context, Lease) error
	Close() error
}

type Factory func(context.Context, Grant, []ma.Multiaddr, *policy.ConnectionBudget) (Gateway, error)

type gatewayPort struct {
	protocol string
	port     uint16
}
type gatewayPlan struct {
	local, gateway netip.Addr
	ports          map[gatewayPort]bool
}

func (p gatewayPlan) allows(protocol string, port uint16) bool {
	return port > 0 && p.ports[gatewayPort{protocol, port}]
}

func defaultPlan(listeners []ma.Multiaddr) (gatewayPlan, error) {
	route, err := netroute.New()
	if err != nil {
		return gatewayPlan{}, err
	}
	_, gateway, local, err := route.Route(net.IPv4zero)
	if err != nil {
		return gatewayPlan{}, err
	}
	gw, gwOK := netip.AddrFromSlice(gateway)
	ip, ipOK := netip.AddrFromSlice(local)
	if !gwOK || !ipOK {
		return gatewayPlan{}, ErrUnavailable
	}
	gw, ip = gw.Unmap(), ip.Unmap()
	if !gw.Is4() || !ip.Is4() || !gw.IsPrivate() || !ip.IsPrivate() || gw == ip {
		return gatewayPlan{}, ErrUnavailable
	}
	owned := false
	for _, address := range listeners {
		endpoint, _, valid := policy.DirectEndpoint(address)
		owned = owned || valid && endpoint.Addr() == ip
	}
	if !owned {
		return gatewayPlan{}, ErrUnavailable
	}
	interfaces, err := net.Interfaces()
	if err != nil {
		return gatewayPlan{}, err
	}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		addresses, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, address := range addresses {
			prefix, err := netip.ParsePrefix(address.String())
			if err == nil && prefix.Addr() == ip && prefix.Contains(gw) {
				plan := gatewayPlan{local: ip, gateway: gw, ports: make(map[gatewayPort]bool)}
				for _, listener := range listeners {
					endpoint, transport, valid := policy.DirectEndpoint(listener)
					if !valid || endpoint.Addr() != ip || len(plan.ports) >= MaxMappings {
						continue
					}
					protocol := "tcp"
					if transport == ma.P_QUIC_V1 {
						protocol = "udp"
					}
					plan.ports[gatewayPort{protocol, endpoint.Port()}] = true
				}
				return plan, nil
			}
		}
	}
	return gatewayPlan{}, ErrUnavailable
}

func Discover(ctx context.Context, grant Grant, listeners []ma.Multiaddr, budget *policy.ConnectionBudget) (Gateway, error) {
	op, cancel, err := grant.operation(ctx, DiscoveryTimeout)
	if err != nil {
		return nil, err
	}
	defer cancel()
	ctx = op
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	plan, err := defaultPlan(listeners)
	if err != nil {
		return nil, err
	}
	pmp := &pmpGateway{plan: plan, grant: grant, budget: budget, owner: &leaseOwner{}}
	if _, err := pmp.externalAddress(ctx); err == nil {
		return pmp, nil
	}
	locations, err := discoverUPnP(ctx, plan, budget)
	if err != nil {
		return nil, err
	}
	for _, location := range locations {
		gateway, err := openUPnP(ctx, grant, plan, location, budget)
		if err == nil {
			return gateway, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return nil, ErrUnavailable
}
