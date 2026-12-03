package links

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/addressbook"
)

// SeedSource supplies explicit approvals, independently of subject-signed records.
// Both introduction sources share the same durable per-computer retry ledger.
type SeedSource interface {
	SeedRoutes(context.Context, time.Time) ([]addressbook.SeedRoute, error)
	ReserveSeedDial(context.Context, addressbook.SeedRoute, time.Time) (*addressbook.DialReservation, error)
	DialSucceeded(context.Context, *addressbook.DialReservation) error
}

func seedIntroduction(route addressbook.SeedRoute) (peer.AddrInfo, error) {
	id, err := peer.Decode(route.Entry.PeerID)
	if err != nil || len(route.Entry.Addresses) == 0 || len(route.Entry.Addresses) > maxAddresses {
		return peer.AddrInfo{}, addressbook.ErrSeedBundle
	}
	info := peer.AddrInfo{ID: id}
	for _, text := range route.Entry.Addresses {
		if len(text) > maxAddressLength {
			return peer.AddrInfo{}, addressbook.ErrSeedBundle
		}
		addr, err := ma.NewMultiaddr(text)
		if err != nil {
			return peer.AddrInfo{}, addressbook.ErrSeedBundle
		}
		entry, err := peer.AddrInfoFromP2pAddr(addr)
		if err != nil || entry.ID != id {
			return peer.AddrInfo{}, addressbook.ErrSeedBundle
		}
		info.Addrs = append(info.Addrs, entry.Addrs...)
	}
	return info, nil
}

type seedRouter struct {
	source            SeedSource
	localID           peer.ID
	permits           func(ma.Multiaddr) bool
	permitsIntroduced func(dialProvenance, ma.Multiaddr) bool
	connected         func(peer.ID, string) bool
	refreshReach      func([]addressbook.SeedRoute, time.Time)
	dial              func(context.Context, addressbook.SeedRoute, *addressbook.DialReservation) error
	cursor            int
	nextCheck         time.Time
}

func (r *seedRouter) tick(ctx context.Context, now time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if now.Before(r.nextCheck) {
		return nil
	}
	routes, err := r.source.SeedRoutes(ctx, now)
	if err != nil {
		return err
	}
	if len(routes) > addressbook.MaxSeedLists*addressbook.MaxSeedEntries {
		return addressbook.ErrSeedBundle
	}
	if r.refreshReach != nil {
		r.refreshReach(routes, now)
	}
	r.nextCheck = now.Add(time.Minute)
	for offset := 0; offset < len(routes); offset++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		index := (r.cursor + offset) % len(routes)
		route := routes[index]
		info, err := seedIntroduction(route)
		if err != nil || info.ID == r.localID || r.connected(info.ID, route.Entry.PublicKey) {
			continue
		}
		permitted := false
		for _, addr := range info.Addrs {
			allowed := r.permits(addr)
			if r.permitsIntroduced != nil {
				allowed = r.permitsIntroduced(dialProvenance{Source: dialApprovedSeed, PublicKey: route.Entry.PublicKey, Mailbox: slices.Contains(route.Entry.Roles, "mailbox"), Relay: slices.Contains(route.Entry.Roles, "relay")}, addr)
			}
			if allowed {
				permitted = true
				break
			}
		}
		if !permitted {
			continue
		}
		receipt, err := r.source.ReserveSeedDial(ctx, route, now)
		// A simultaneous local disable/update revokes this snapshot. Refresh later.
		if errors.Is(err, addressbook.ErrSeedApproval) || errors.Is(err, addressbook.ErrRetryFull) {
			continue
		}
		if err != nil {
			return err
		}
		if receipt == nil {
			continue
		}
		if receipt.NextAttempt().Before(r.nextCheck) {
			r.nextCheck = receipt.NextAttempt()
		}
		if !receipt.Granted() {
			continue
		}
		r.cursor = (index + 1) % len(routes)
		if next := now.Add(time.Second); next.Before(r.nextCheck) {
			r.nextCheck = next
		}
		if err := r.dial(ctx, route, receipt); err == nil {
			return r.source.DialSucceeded(ctx, receipt)
		}
		return ctx.Err()
	}
	return nil
}

func (s *Service) startSeedRouting(r *serviceScope) {
	source, ok := s.opts.Records.(SeedSource)
	if !ok {
		return
	}
	router := seedRouter{source: source, localID: r.localID, permits: func(address ma.Multiaddr) bool { return r.gater.permitsRoute(address) },
		permitsIntroduced: r.gater.introducedRoute,
		refreshReach:      r.refreshReachAuthorities,
		connected: func(id peer.ID, public string) bool {
			r.mu.Lock()
			defer r.mu.Unlock()
			if r.introductions[id] != nil {
				return true
			}
			known, ok := r.peers[public]
			return ok && time.Since(known.LastSeen) < peerFreshness && peerConnected(r.h.Network(), id)
		},
		dial: func(ctx context.Context, route addressbook.SeedRoute, receipt *addressbook.DialReservation) error {
			info, err := seedIntroduction(route)
			if err != nil {
				return err
			}
			return s.introduceWithRecord(ctx, r, info, false, nil, receipt)
		}}
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		fail := func(err error) {
			if r.ctx.Err() == nil {
				select {
				case r.failures <- err:
				default:
				}
			}
		}
		defer func() {
			if failure := recover(); failure != nil {
				fail(i18n.Errorf("transport.errorSeedRouterPanicked", failure))
			}
		}()
		var updates <-chan struct{}
		if source, ok := source.(interface{ SeedUpdates() <-chan struct{} }); ok {
			updates = source.SeedUpdates()
		}
		timer := time.NewTimer(0)
		defer timer.Stop()
		for {
			select {
			case <-r.ctx.Done():
				return
			case <-r.seedRoutingWake:
				router.nextCheck = time.Time{}
			case _, open := <-updates:
				if !open {
					updates = nil
					continue
				}
				router.nextCheck = time.Time{}
			case <-timer.C:
			}
			if err := router.tick(r.ctx, time.Now()); err != nil {
				if !errors.Is(err, ErrContactsUnavailable) && !errors.Is(err, ErrContactsBusy) {
					fail(err)
					return
				}
				router.nextCheck = time.Now().Add(time.Second)
			}
			timer.Reset(max(time.Millisecond, time.Until(router.nextCheck)))
		}
	}()
}
