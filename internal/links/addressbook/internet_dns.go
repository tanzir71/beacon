package addressbook

import (
	"context"
	"net/netip"
	"net/url"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
)

// AuthorizeInternetDNSFor authorizes ONE DNS socket immediately before I/O.
// The owned resolver supplies its configured server, never a DNS reply or list.
// An absolute, exact approved hostname prevents search-suffix expansion. DNS
// sockets share the attempt deadline/quota even across reservation copies.
func (b *Book) AuthorizeInternetDNSFor(ctx, lifetime context.Context, reservation *InternetReservation, hostname, network string, server netip.AddrPort, now time.Time) (context.Context, context.CancelFunc, error) {
	if err := lifetime.Err(); err != nil {
		return nil, nil, err
	}
	if reservation == nil || reservation.dnsUsed == nil || network != "udp" && network != "tcp" || !server.IsValid() || server.Port() == 0 {
		return nil, nil, ErrSeedApproval
	}
	endpoint, err := url.Parse(reservation.route.URL)
	if err != nil || hostname != endpoint.Hostname()+"." {
		return nil, nil, ErrSeedApproval
	}
	if _, err := netip.ParseAddr(endpoint.Hostname()); err == nil {
		return nil, nil, ErrSeedApproval
	}
	address := server.Addr().Unmap()
	localDNS := address.IsLinkLocalUnicast()
	if !localDNS {
		if _, valid := canonicalWANAddress(address); !valid {
			return nil, nil, ErrSeedApproval
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return nil, nil, ErrClosed
	}
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, storeError(err)
	}
	defer func() { _ = tx.Rollback() }()
	budget, err := b.readWANBudget(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	at, err := budget.clock(now.UnixMilli())
	if err != nil {
		return nil, nil, err
	}
	if err := b.checkInternetReservation(ctx, tx, reservation, at); err != nil {
		return nil, nil, err
	}
	if reservation.used.Load() || int(reservation.dnsUsed.Load()) >= policy.Internet().DNSSockets {
		return nil, nil, ErrSeedApproval
	}
	// Link-local resolvers cannot be WAN destinations. Private/loopback resolvers
	// are conservatively charged; source/capacity/byte checks still cover all DNS.
	if !localDNS {
		if err := budget.admit(address, at); err != nil {
			return nil, nil, err
		}
	} else {
		budget.UpdatedAt = at
	}
	if err := b.writeWANBudget(ctx, tx, budget); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, storeError(err)
	}
	reservation.dnsUsed.Add(1)
	lease, cancel := context.WithTimeout(lifetime, time.Unix(reservation.route.ExpiresAt, 0).Sub(time.UnixMilli(at)))
	stop := context.AfterFunc(reservation.route.epoch.ctx, cancel)
	return lease, func() { stop(); cancel() }, nil
}
