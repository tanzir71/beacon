package phone

import (
	"net"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"testing"
)

func TestPhoneLANScopeSmoke(t *testing.T) {
	scope := LANScope{Port: 8080, Bound: netip.IPv4Unspecified()}
	interfaces, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	var local netip.Addr
	for _, device := range interfaces {
		addresses, _ := device.Addrs()
		for _, address := range addresses {
			prefix, err := netip.ParsePrefix(address.String())
			if err == nil && prefix.Addr().Is4() && prefix.Addr().IsPrivate() && ownedPrefix(prefix.Addr(), func(netip.Prefix) bool { return true }) {
				local = prefix.Addr()
				break
			}
		}
		if local.IsValid() {
			break
		}
	}
	if !local.IsValid() {
		t.Skip("requires an actual local-network interface")
	}
	scope.Preferred = func() netip.Addr { return local }
	origin, err := scope.Origin()
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(origin)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		host, remote, forward string
		allowed               bool
	}{
		{parsed.Host, net.JoinHostPort(local.String(), "51000"), "", true},
		{parsed.Host, "203.0.113.7:51000", "", false},
		{parsed.Host, "127.0.0.1:51000", "203.0.113.7", false},
		{"attacker.example:8080", net.JoinHostPort(local.String(), "51000"), "", false},
		{net.JoinHostPort(local.String(), "9999"), net.JoinHostPort(local.String(), "51000"), "", false},
	} {
		req := httptest.NewRequestWithContext(t.Context(), "GET", "http://"+tc.host+Prefix, nil)
		req.RemoteAddr = tc.remote
		if tc.forward != "" {
			req.Header.Set("X-Forwarded-For", tc.forward)
		}
		if scope.Allows(req) != tc.allowed {
			t.Fatal("LAN/proxy authority", tc.host, tc.remote, tc.allowed)
		}
	}
	scope.Bound = netip.MustParseAddr("127.0.0.1")
	if _, err := scope.Origin(); err == nil {
		t.Fatal("loopback-only listener issued phone QR")
	}
}
