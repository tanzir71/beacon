package links

import (
	"context"
	"errors"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/addressbook"
)

// RecordSource supplies owned signed bytes and durably reserves per-peer retries.
// Transport always revalidates the signature, expiry and current path policy.
type RecordSource interface {
	Records(context.Context, time.Time) ([][]byte, error)
	ReserveDial(context.Context, []byte, time.Time) (*addressbook.DialReservation, error)
	DialSucceeded(context.Context, *addressbook.DialReservation) error
}

type recordRouter struct {
	source            RecordSource
	localID           peer.ID
	permits           func(ma.Multiaddr) bool
	permitsIntroduced func(dialProvenance, ma.Multiaddr) bool
	connected         func(peer.ID, string) bool
	dial              func(context.Context, []byte, *addressbook.DialReservation) error
	refresh           func(context.Context, [][]byte, time.Time) error
	cursor            int
	nextCheck         time.Time
}

// One bounded group per tick. Advance fairly past a failing peer; per-peer
// backoff and the TCP/QUIC transport budget are separate admission boundaries.
func (r *recordRouter) tick(ctx context.Context, now time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if now.Before(r.nextCheck) {
		return nil
	}
	wires, err := r.source.Records(ctx, now)
	if err != nil {
		return err
	}
	if len(wires) > addressbook.MaxRecords {
		return addressbook.ErrRecord
	}
	if r.refresh != nil {
		if err := r.refresh(ctx, wires, now); err != nil {
			return err
		}
	}
	r.nextCheck = now.Add(time.Minute)
	for offset := 0; offset < len(wires); offset++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		index := (r.cursor + offset) % len(wires)
		wire := wires[index]
		info, proof, _, err := recordIntroduction(wire, now)
		if err != nil || info.ID == r.localID || r.connected(info.ID, proof.PublicKey) {
			continue
		}
		permitted := false
		for _, addr := range info.Addrs {
			allowed := r.permits(addr)
			if r.permitsIntroduced != nil {
				allowed = r.permitsIntroduced(proof, addr)
			}
			if allowed {
				permitted = true
				break
			}
		}
		if !permitted {
			continue
		}
		reservation, err := r.source.ReserveDial(ctx, wire, now)
		if errors.Is(err, addressbook.ErrRetryFull) {
			continue
		}
		if err != nil {
			return err
		}
		if reservation == nil {
			continue
		}
		if reservation.NextAttempt().Before(r.nextCheck) {
			r.nextCheck = reservation.NextAttempt()
		}
		if !reservation.Granted() {
			continue
		}
		r.cursor = (index + 1) % len(wires)
		// Give another eligible peer a turn without spinning on this address.
		if next := now.Add(time.Second); next.Before(r.nextCheck) {
			r.nextCheck = next
		}
		if err := r.dial(ctx, wire, reservation); err == nil {
			return r.source.DialSucceeded(ctx, reservation)
		}
		// Failure already owns its persisted next attempt. No hidden immediate retry.
		return ctx.Err()
	}
	return nil
}

func (s *Service) startRecordRouting(r *serviceScope) {
	if s.opts.Records == nil {
		return
	}
	router := recordRouter{source: s.opts.Records, localID: r.localID, permits: func(address ma.Multiaddr) bool { return r.gater.permitsRoute(address) },
		permitsIntroduced: r.gater.introducedRoute,
		refresh: func(ctx context.Context, wires [][]byte, now time.Time) error {
			return s.refreshIngress(ctx, r, wires, now)
		},
		connected: func(id peer.ID, public string) bool {
			r.mu.Lock()
			defer r.mu.Unlock()
			if r.introductions[id] != nil {
				return true
			}
			known, ok := r.peers[public]
			return ok && time.Since(known.LastSeen) < peerFreshness && peerConnected(r.h.Network(), id)
		},
		dial: func(ctx context.Context, wire []byte, receipt *addressbook.DialReservation) error {
			info, _, _, err := recordIntroduction(wire, time.Now())
			if err != nil {
				return err
			}
			return s.introduceWithRecord(ctx, r, info, false, wire, receipt)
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
				fail(i18n.Errorf("transport.errorRecordRouterPanicked", failure))
			}
		}()
		var updates <-chan struct{}
		if source, ok := s.opts.Records.(interface{ RoutingUpdates() <-chan struct{} }); ok {
			updates = source.RoutingUpdates()
		}
		timer := time.NewTimer(0)
		defer timer.Stop()
		for {
			select {
			case <-r.ctx.Done():
				return
			case <-r.routingWake:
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
