package router

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/huin/goupnp"
	"github.com/huin/goupnp/dcps/internetgateway2"
	"github.com/huin/goupnp/soap"
	"github.com/tanzir71/beacon/internal/links/policy"
)

type upnpClient interface {
	GetExternalIPAddressCtx(context.Context) (string, error)
	GetSpecificPortMappingEntryCtx(context.Context, string, uint16, string) (uint16, string, bool, string, uint32, error)
	AddPortMappingCtx(context.Context, string, uint16, string, uint16, string, bool, string, uint32) error
	DeletePortMappingCtx(context.Context, string, uint16, string) error
}

type upnpGateway struct {
	plan        gatewayPlan
	grant       Grant
	client      upnpClient
	http        *gatewayHTTP
	owner       *leaseOwner
	description string
	closed      atomic.Bool
}

func openUPnP(ctx context.Context, grant Grant, plan gatewayPlan, location *url.URL, budget *policy.ConnectionBudget) (Gateway, error) {
	op, cancel, err := grant.operation(ctx, DiscoveryTimeout)
	if err != nil {
		return nil, err
	}
	defer cancel()
	ctx = op
	if !validGatewayURL(plan, location) {
		return nil, ErrResponse
	}
	bound, client := newGatewayHTTP(plan, budget)
	failed := true
	defer func() {
		if failed {
			bound.close()
		}
	}()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, location.String(), nil)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, ErrResponse
	}
	var root goupnp.RootDevice
	decoder := xml.NewDecoder(response.Body)
	decoder.DefaultSpace = goupnp.DeviceXMLNamespace
	if err := decoder.Decode(&root); err != nil {
		return nil, err
	}
	base := location
	if root.URLBaseStr != "" {
		base, err = url.Parse(root.URLBaseStr)
		if err != nil || !validGatewayURL(plan, base) {
			return nil, ErrResponse
		}
	}
	root.SetURLBase(base)
	var chosen upnpClient
	for _, kind := range []string{internetgateway2.URN_WANIPConnection_2, internetgateway2.URN_WANIPConnection_1, internetgateway2.URN_WANPPPConnection_1} {
		for _, service := range root.Device.FindService(kind) {
			if !service.ControlURL.Ok || !validGatewayURL(plan, &service.ControlURL.URL) {
				continue
			}
			sc := goupnp.ServiceClient{SOAPClient: service.NewSOAPClient(), RootDevice: &root, Service: service}
			sc.SOAPClient.HTTPClient = client
			switch kind {
			case internetgateway2.URN_WANIPConnection_2:
				chosen = &internetgateway2.WANIPConnection2{ServiceClient: sc}
			case internetgateway2.URN_WANIPConnection_1:
				chosen = &internetgateway2.WANIPConnection1{ServiceClient: sc}
			case internetgateway2.URN_WANPPPConnection_1:
				chosen = &internetgateway2.WANPPPConnection1{ServiceClient: sc}
			}
			break
		}
		if chosen != nil {
			break
		}
	}
	if chosen == nil {
		return nil, ErrUnavailable
	}
	var token [8]byte
	if _, err := rand.Read(token[:]); err != nil {
		return nil, err
	}
	gateway := &upnpGateway{plan: plan, grant: grant, client: chosen, http: bound, owner: &leaseOwner{}, description: "Beacon " + hex.EncodeToString(token[:])}
	if _, err := gateway.externalAddress(ctx); err != nil {
		return nil, err
	}
	failed = false
	return gateway, nil
}

func (u *upnpGateway) LocalIP() netip.Addr { return u.plan.local }
func (u *upnpGateway) Close() error        { u.closed.Store(true); u.http.close(); return nil }

func (u *upnpGateway) externalAddress(ctx context.Context) (netip.Addr, error) {
	if !u.grant.Enabled() {
		return netip.Addr{}, ErrConsent
	}
	if u.closed.Load() {
		return netip.Addr{}, ErrClosed
	}
	if err := ctx.Err(); err != nil {
		return netip.Addr{}, err
	}
	text, err := u.client.GetExternalIPAddressCtx(ctx)
	if err != nil {
		return netip.Addr{}, err
	}
	ip, err := netip.ParseAddr(text)
	if err != nil || !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsLoopback() || ip.IsPrivate() {
		return netip.Addr{}, ErrResponse
	}
	return ip, nil
}

type upnpEntry struct {
	owned, enabled bool
	seconds        uint32
}

func (u *upnpGateway) entry(ctx context.Context, lease Lease) (upnpEntry, error) {
	port, client, enabled, description, seconds, err := u.client.GetSpecificPortMappingEntryCtx(ctx, "", lease.External.Port(), strings.ToUpper(lease.Protocol))
	if err != nil {
		return upnpEntry{}, err
	}
	return upnpEntry{owned: port == lease.Internal && client == u.plan.local.String() && description == u.description, enabled: enabled, seconds: seconds}, nil
}

func noUPnPEntry(err error) bool {
	var fault *soap.SOAPFaultError
	return errors.As(err, &fault) && fault.Detail.UPnPError.Errorcode == 714
}

func (u *upnpGateway) Add(ctx context.Context, protocol string, port uint16, previous Lease) (Lease, error) {
	if !u.plan.allows(protocol, port) {
		return Lease{}, ErrResponse
	}
	op, cancel, err := u.grant.operation(ctx, OperationTimeout)
	if err != nil {
		return previous, err
	}
	defer cancel()
	ctx = op
	ip, err := u.externalAddress(ctx)
	if err != nil {
		return previous, err
	}
	external := port
	if previous.owner == u.owner && previous.Internal == port && previous.Protocol == protocol && previous.External.IsValid() {
		external = previous.External.Port()
	}
	lease := Lease{Protocol: protocol, Internal: port, External: netip.AddrPortFrom(ip, external), Expires: time.Now().Add(LeaseDuration), owner: u.owner}
	entry, err := u.entry(ctx, lease)
	if err != nil && !noUPnPEntry(err) {
		return previous, err
	}
	if err == nil && !entry.owned {
		return previous, ErrUnavailable
	}
	if err := ctx.Err(); err != nil {
		return previous, err
	}
	err = u.client.AddPortMappingCtx(ctx, "", external, strings.ToUpper(protocol), port, u.plan.local.String(), true, u.description, uint32(LeaseDuration/time.Second))
	if err != nil {
		return lease, err
	}
	entry, err = u.entry(ctx, lease)
	if err != nil || !entry.owned || !entry.enabled || entry.seconds == 0 || entry.seconds > uint32(LeaseDuration/time.Second) {
		return lease, ErrResponse
	}
	lease.Confirmed = true
	lease.Expires = time.Now().Add(time.Duration(entry.seconds) * time.Second)
	return lease, nil
}

func (u *upnpGateway) Remove(ctx context.Context, lease Lease) error {
	if lease.owner != u.owner || lease.Internal == 0 || lease.Protocol != "tcp" && lease.Protocol != "udp" || !lease.External.IsValid() {
		return ErrResponse
	}
	if u.closed.Load() {
		return ErrClosed
	}
	op, cancel := context.WithTimeout(ctx, OperationTimeout)
	defer cancel()
	ctx = op
	entry, err := u.entry(ctx, lease)
	if noUPnPEntry(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !entry.owned {
		return ErrResponse
	}
	return u.client.DeletePortMappingCtx(ctx, "", lease.External.Port(), strings.ToUpper(lease.Protocol))
}
