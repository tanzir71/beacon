package router

import (
	"context"
	"net"
	"net/netip"
	"sync/atomic"
	"time"

	natpmp "github.com/jackpal/go-nat-pmp"
	"github.com/tanzir71/beacon/internal/links/policy"
)

type pmpGateway struct {
	plan   gatewayPlan
	grant  Grant
	budget *policy.ConnectionBudget
	owner  *leaseOwner
	closed atomic.Bool
}

func (p *pmpGateway) LocalIP() netip.Addr { return p.plan.local }
func (p *pmpGateway) Close() error        { p.closed.Store(true); return nil }

func (p *pmpGateway) client(ctx context.Context, cleanup bool) (*natpmp.Client, func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if p.closed.Load() {
		return nil, nil, ErrClosed
	}
	if !cleanup && !p.grant.Enabled() {
		return nil, nil, ErrConsent
	}
	// The maintained client has no context-aware transport. A sub-250ms total
	// timeout permits one standard datagram, without its later retransmissions.
	// The owner joins the synchronous call; no detached cancellation goroutine.
	timeout := 200 * time.Millisecond
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) < timeout {
		timeout = time.Until(deadline)
	}
	if timeout <= 0 {
		return nil, nil, context.DeadlineExceeded
	}
	release, ok := p.budget.Acquire(policy.AuxiliaryConnection)
	if !ok {
		return nil, nil, ErrUnavailable
	}
	return natpmp.NewClientWithLocalAndTimeout(net.IP(p.plan.gateway.AsSlice()), net.IP(p.plan.local.AsSlice()), timeout), release, nil
}

func (p *pmpGateway) externalAddress(ctx context.Context) (netip.Addr, error) {
	client, release, err := p.client(ctx, false)
	if err != nil {
		return netip.Addr{}, err
	}
	defer release()
	result, err := client.GetExternalAddress()
	if err != nil {
		return netip.Addr{}, err
	}
	ip := netip.AddrFrom4(result.ExternalIPAddress)
	if !ip.IsGlobalUnicast() || ip.IsLoopback() || ip.IsPrivate() {
		return netip.Addr{}, ErrResponse
	}
	return ip, nil
}

func (p *pmpGateway) Add(ctx context.Context, protocol string, port uint16, previous Lease) (Lease, error) {
	if !p.plan.allows(protocol, port) {
		return Lease{}, ErrResponse
	}
	op, cancel, err := p.grant.operation(ctx, OperationTimeout)
	if err != nil {
		return previous, err
	}
	defer cancel()
	ctx = op
	ip, err := p.externalAddress(ctx)
	if err != nil {
		return previous, err
	}
	external := port
	if previous.owner == p.owner && previous.Internal == port && previous.Protocol == protocol && previous.External.IsValid() {
		external = previous.External.Port()
	}
	client, release, err := p.client(ctx, false)
	if err != nil {
		return previous, err
	}
	defer release()
	lease := Lease{Protocol: protocol, Internal: port, External: netip.AddrPortFrom(ip, external), Expires: time.Now().Add(LeaseDuration), owner: p.owner}
	result, err := client.AddPortMapping(protocol, int(port), int(external), int(LeaseDuration/time.Second))
	if err != nil {
		return lease, err
	}
	if result.InternalPort != port || result.MappedExternalPort == 0 || result.PortMappingLifetimeInSeconds == 0 || result.PortMappingLifetimeInSeconds > uint32(LeaseDuration/time.Second) {
		return lease, ErrResponse
	}
	lease.External = netip.AddrPortFrom(ip, result.MappedExternalPort)
	lease.Expires = time.Now().Add(time.Duration(result.PortMappingLifetimeInSeconds) * time.Second)
	lease.Confirmed = true
	return lease, nil
}

func (p *pmpGateway) Remove(ctx context.Context, lease Lease) error {
	if lease.owner != p.owner || lease.Internal == 0 || lease.Protocol != "tcp" && lease.Protocol != "udp" {
		return ErrResponse
	}
	op, cancel := context.WithTimeout(ctx, OperationTimeout)
	defer cancel()
	client, release, err := p.client(op, true)
	if err != nil {
		return err
	}
	defer release()
	// NAT-PMP deletion is scoped to this client's internal IP/protocol/port.
	// Lifetime and requested external port must both be zero (RFC 6886).
	result, err := client.AddPortMapping(lease.Protocol, int(lease.Internal), 0, 0)
	if err != nil {
		return err
	}
	if result.InternalPort != lease.Internal || result.PortMappingLifetimeInSeconds != 0 {
		return ErrResponse
	}
	return nil
}
