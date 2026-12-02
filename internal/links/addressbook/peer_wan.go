package addressbook

import (
	"context"
	"net/netip"
	"time"

	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/policy"
)

// AuthorizeWANAddressFor atomically charges the shared persisted WAN destination
// ledger while claiming one exact current signed peer address. TCP, QUIC and WSS
// do not have separate quotas. The transport still owns current path policy,
// connection capacity and byte admission at its raw socket boundary.
func (r *DialReservation) AuthorizeWANAddressFor(ctx, lifetime context.Context, address string, now time.Time) (context.Context, context.CancelFunc, error) {
	if _, valid := directWANAddress(address); !valid {
		return nil, nil, ErrRecord
	}
	return r.authorizeAddressFor(ctx, lifetime, address, now, true)
}

func directWANAddress(text string) (netip.Addr, bool) {
	if len(text) == 0 || len(text) > maxAddressSize {
		return netip.Addr{}, false
	}
	addr, err := ma.NewMultiaddr(text)
	if err != nil || addr.String() != text {
		return netip.Addr{}, false
	}
	endpoint, _, valid := policy.DirectEndpoint(addr)
	return endpoint.Addr(), valid && endpoint.Addr().IsGlobalUnicast()
}
