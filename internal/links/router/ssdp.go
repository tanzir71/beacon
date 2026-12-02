package router

import (
	"bufio"
	"bytes"
	"context"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"time"

	"github.com/huin/goupnp/ssdp"
	"github.com/tanzir71/beacon/internal/links/policy"
	"golang.org/x/net/ipv4"
)

const gatewaySSDP = "239.255.255.250:1900"

type gatewayHTTPU struct {
	plan   gatewayPlan
	budget *policy.ConnectionBudget
}

func (u gatewayHTTPU) DoWithContext(request *http.Request, sends int) ([]*http.Response, error) {
	if request.Method != "M-SEARCH" || request.Host != gatewaySSDP || sends != 1 || request.Context().Err() != nil {
		return nil, ErrResponse
	}
	var encoded bytes.Buffer
	if err := request.Write(&encoded); err != nil {
		return nil, err
	}
	if encoded.Len() > 2048 {
		return nil, ErrResponse
	}
	release, ok := u.budget.Acquire(policy.AuxiliaryConnection)
	if !ok {
		return nil, ErrUnavailable
	}
	defer release()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IP(u.plan.local.AsSlice())})
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	closed := make(chan struct{})
	stop := context.AfterFunc(request.Context(), func() { _ = conn.Close(); close(closed) })
	defer func() {
		if !stop() {
			<-closed
		}
	}()
	packet := ipv4.NewPacketConn(conn)
	if err := packet.SetMulticastTTL(1); err != nil {
		return nil, err
	}
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var chosen *net.Interface
	for _, iface := range interfaces {
		addresses, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, address := range addresses {
			prefix, err := netip.ParsePrefix(address.String())
			if err == nil && prefix.Addr() == u.plan.local {
				copy := iface
				chosen = &copy
				break
			}
		}
		if chosen != nil {
			break
		}
	}
	if chosen == nil {
		return nil, ErrUnavailable
	}
	if err := packet.SetMulticastInterface(chosen); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(2100 * time.Millisecond)
	if limit, ok := request.Context().Deadline(); ok && limit.Before(deadline) {
		deadline = limit
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return nil, err
	}
	if _, err := conn.WriteToUDP(encoded.Bytes(), net.UDPAddrFromAddrPort(netip.MustParseAddrPort(gatewaySSDP))); err != nil {
		return nil, err
	}
	var responses []*http.Response
	var data [4096]byte
	// Count every datagram, including hostile/irrelevant responses. A LAN flood
	// cannot grow the SDK's response slice or keep this owner parsing forever.
	for range 16 {
		n, source, err := conn.ReadFromUDPAddrPort(data[:])
		if err != nil {
			if request.Context().Err() != nil {
				return nil, request.Context().Err()
			}
			if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
				break
			}
			return nil, err
		}
		if source.Addr().Unmap() != u.plan.gateway || n == len(data) {
			continue
		}
		response, err := http.ReadResponse(bufio.NewReader(bytes.NewReader(data[:n])), request)
		if err != nil {
			continue
		}
		location, err := url.Parse(response.Header.Get("Location"))
		if err != nil || !validGatewayURL(u.plan, location) || response.StatusCode != http.StatusOK {
			_ = response.Body.Close()
			continue
		}
		responses = append(responses, response)
		if len(responses) == 4 {
			break
		}
	}
	return responses, nil
}

func discoverUPnP(ctx context.Context, plan gatewayPlan, budget *policy.ConnectionBudget) ([]*url.URL, error) {
	var locations []*url.URL
	seen := make(map[string]bool)
	for _, target := range []string{"urn:schemas-upnp-org:device:InternetGatewayDevice:1", "urn:schemas-upnp-org:device:InternetGatewayDevice:2"} {
		op, cancel := context.WithTimeout(ctx, 2200*time.Millisecond)
		responses, err := ssdp.RawSearch(op, gatewayHTTPU{plan: plan, budget: budget}, target, 1)
		cancel()
		if err != nil && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		for _, response := range responses {
			location, err := response.Location()
			_ = response.Body.Close()
			if err == nil && validGatewayURL(plan, location) && !seen[location.String()] && len(locations) < 4 {
				seen[location.String()] = true
				locations = append(locations, location)
			}
		}
		if len(locations) > 0 {
			break
		}
	}
	return locations, nil
}
