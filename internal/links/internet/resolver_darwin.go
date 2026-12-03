//go:build darwin

package internet

import (
	"context"
	"net/netip"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
)

func configuredResolvers(ctx context.Context, hostname string) ([]netip.AddrPort, error) {
	limits := policy.Internet()
	ctx, cancel := context.WithTimeout(ctx, time.Duration(limits.DNSSocketMillis)*time.Millisecond)
	defer cancel()
	// Local configuration only: never scutil's hostname/reachability query modes
	// or the system DNS lookup API, which would bypass our numeric socket guard.
	wire, err := runOfflineQuery(ctx, int(limits.DNSConfigBytes), "/usr/sbin/scutil", "--dns")
	if err != nil {
		return nil, err
	}
	return parseDarwinResolvers(wire, hostname)
}
