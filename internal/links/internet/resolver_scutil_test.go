package internet

import (
	"net/netip"
	"strings"
	"testing"
)

func TestDarwinResolverSelectionSmoke(t *testing.T) {
	configuration := []byte(`DNS configuration
resolver #1
  search domain[0] : ignored.example
  nameserver[0] : 192.0.2.53
  order : 200000
resolver #2
  domain : private.example
  nameserver[0] : 192.0.2.54
  order : 100
resolver #3
  domain : deep.private.example
  nameserver[0] : fe80::53
  if_index : 4 (en0)
  order : 200000
resolver #4
  domain : local
  options : mdns
  port : 5353
DNS configuration (for scoped queries)
resolver #1
  nameserver[0] : 192.0.2.99
`)
	for host, want := range map[string]string{"approved.example.": "192.0.2.53:53", "a.private.example.": "192.0.2.54:53", "a.deep.private.example.": "[fe80::53%4]:53", "notprivate.example.": "192.0.2.53:53"} {
		servers, err := parseDarwinResolvers(configuration, host)
		if err != nil || len(servers) != 1 || servers[0] != netip.MustParseAddrPort(want) {
			t.Fatal("selected domain leaked to a different resolver", host, servers, err)
		}
	}
	if _, err := parseDarwinResolvers(configuration, "printer.local."); err == nil {
		t.Fatal("mDNS fell back to unicast")
	}
	broken := strings.Replace(string(configuration), "nameserver[0] : 192.0.2.54", "nameserver[0] : dns.invalid", 1)
	if _, err := parseDarwinResolvers([]byte(broken), "a.private.example."); err == nil {
		t.Fatal("selected malformed resolver fell back")
	}
}
