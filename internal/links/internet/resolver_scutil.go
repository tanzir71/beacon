package internet

import (
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/tanzir71/beacon/internal/links/policy"
)

type darwinResolver struct {
	domain  string
	servers []string
	order   int
	zone    string
	blocked bool // mDNS/scoped/custom-port resolvers cannot be silently bypassed.
}

// Preserve macOS split-DNS selection without handing the OS a hostname to look
// up. Only the longest matching domain, then the lowest configured order wins.
// Never append search domains or fall back from a selected private domain to an
// unrelated default resolver. Scoped queries belong to another interface owner.
func parseDarwinResolvers(wire []byte, hostname string) ([]netip.AddrPort, error) {
	limits := policy.Internet()
	if int64(len(wire)) > limits.DNSConfigBytes {
		return nil, ErrAdmission
	}
	hostname = strings.TrimSuffix(strings.ToLower(hostname), ".")
	if !resolverDomain(hostname) {
		return nil, ErrAdmission
	}
	var resolvers []darwinResolver
	for _, line := range strings.Split(string(wire), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "DNS configuration (for ") {
			break
		}
		if strings.HasPrefix(line, "resolver #") {
			if len(resolvers) >= limits.DNSAdapters {
				return nil, ErrAdmission
			}
			resolvers = append(resolvers, darwinResolver{order: 200000})
			continue
		}
		if len(resolvers) == 0 {
			continue
		}
		key, value, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		resolver := &resolvers[len(resolvers)-1]
		switch {
		case key == "domain":
			resolver.domain = strings.TrimSuffix(strings.ToLower(value), ".")
			if resolver.domain != "" && !resolverDomain(resolver.domain) {
				return nil, ErrAdmission
			}
		case strings.HasPrefix(key, "nameserver["):
			if len(resolver.servers) >= limits.DNSAdapters {
				return nil, ErrAdmission
			}
			resolver.servers = append(resolver.servers, value)
		case key == "order":
			order, err := strconv.ParseUint(value, 10, 32)
			if err != nil {
				return nil, ErrAdmission
			}
			resolver.order = int(order)
		case key == "if_index":
			fields := strings.Fields(value)
			if len(fields) == 0 {
				return nil, ErrAdmission
			}
			zone, err := strconv.ParseUint(fields[0], 10, 32)
			if err != nil || zone == 0 {
				return nil, ErrAdmission
			}
			resolver.zone = fields[0]
		case key == "options":
			resolver.blocked = resolver.blocked || slices.Contains(strings.Fields(value), "mdns")
		case key == "flags":
			resolver.blocked = resolver.blocked || slices.Contains(strings.Fields(strings.ReplaceAll(value, ",", " ")), "Scoped")
		case key == "port":
			resolver.blocked = resolver.blocked || value != "53"
		}
	}
	selected := -1
	for index, resolver := range resolvers {
		if resolver.domain != "" && hostname != resolver.domain && !strings.HasSuffix(hostname, "."+resolver.domain) {
			continue
		}
		if selected < 0 || len(resolver.domain) > len(resolvers[selected].domain) || len(resolver.domain) == len(resolvers[selected].domain) && resolver.order < resolvers[selected].order {
			selected = index
		}
	}
	if selected < 0 || resolvers[selected].blocked {
		return nil, ErrAdmission
	}
	resolver := resolvers[selected]
	var configuration strings.Builder
	for _, value := range resolver.servers {
		address, err := netip.ParseAddr(value)
		if err != nil {
			return nil, ErrAdmission
		}
		if address.IsLinkLocalUnicast() && address.Zone() == "" {
			if resolver.zone == "" {
				return nil, ErrAdmission
			}
			address = address.WithZone(resolver.zone)
		}
		configuration.WriteString("nameserver " + address.String() + "\n")
	}
	return parseResolvers([]byte(configuration.String()))
}

func resolverDomain(domain string) bool {
	if len(domain) == 0 || len(domain) > 253 {
		return false
	}
	for _, label := range strings.Split(domain, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, letter := range label {
			if letter != '-' && (letter < 'a' || letter > 'z') && (letter < '0' || letter > '9') {
				return false
			}
		}
	}
	return true
}
