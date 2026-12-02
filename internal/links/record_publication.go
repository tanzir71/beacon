package links

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/libp2p/go-libp2p/core/event"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/p2p/host/eventbus"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func (s *Service) prepareRecordExchange(r *serviceScope) error {
	store, ok := s.opts.Records.(recordExchangeStore)
	if !ok {
		return nil
	}
	subscription, err := r.h.EventBus().Subscribe(new(event.EvtLocalAddressesUpdated), eventbus.BufSize(1))
	if err != nil {
		return err
	}
	r.exchange = &recordExchangeScope{s: s, r: r, store: store, wake: make(chan struct{}, 1), subscription: subscription, addressChanges: make(chan struct{}, 1)}
	r.h.SetStreamHandler(recordExchangeProtocol, r.exchange.serve)
	// SDK address notifications are synchronous. Drain as soon as subscribed:
	// adding the circuit listener below can emit before publication starts.
	// Coalesce hints only; publication reads the actual latest host addresses.
	x := r.exchange
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		defer x.close()
		defer func() {
			if recover() != nil {
				x.failure(i18n.Errorf("transport.errorRecordExchangeWorkerPanicked"))
			}
		}()
		for {
			select {
			case <-r.ctx.Done():
				return
			case _, open := <-subscription.Out():
				if !open {
					return
				}
				select {
				case x.addressChanges <- struct{}{}:
				default:
				}
			}
		}
	}()
	return nil
}

func (x *recordExchangeScope) failure(err error) {
	if err != nil && x.r.ctx.Err() == nil {
		select {
		case x.r.failures <- err:
		default:
		}
	}
}

func (x *recordExchangeScope) storeFailure(ctx context.Context, err error) error {
	if err != nil && ctx.Err() == nil && !errors.Is(err, ErrContactsUnavailable) && !errors.Is(err, ErrContactsBusy) && !errors.Is(err, addressbook.ErrFull) && !errors.Is(err, addressbook.ErrExpired) && !errors.Is(err, addressbook.ErrRecord) {
		x.failure(err)
	}
	return err
}

func (x *recordExchangeScope) refreshPublication(now time.Time) error {
	addresses := x.s.Addresses()
	roles := x.r.gater.publishedRoles()
	x.mu.Lock()
	if !slices.Equal(addresses, x.addresses) || !slices.Equal(roles, x.roles) {
		x.wire = nil
		x.issued = 0
		x.expires = 0
		x.addresses = slices.Clone(addresses)
		x.roles = slices.Clone(roles)
	}
	x.mu.Unlock()
	if !x.allowed() || len(addresses) == 0 {
		return nil
	}
	var wire []byte
	var err error
	if len(roles) > 0 {
		store, ok := x.store.(roleExchangeStore)
		if !ok {
			return ErrRecordExchange
		}
		wire, _, err = store.PublishLocalRoles(x.r.ctx, addresses, roles, now)
	} else {
		wire, _, err = x.store.PublishLocal(x.r.ctx, addresses, now)
	}
	if err != nil {
		return err
	}
	record, err := addressbook.Verify(wire, now)
	if err != nil {
		return err
	}
	if !slices.Equal(record.Roles, roles) {
		return ErrRecordExchange
	}
	x.mu.Lock()
	changed := !bytes.Equal(wire, x.wire)
	if changed {
		x.wire = bytes.Clone(wire)
		x.issued = record.IssuedAt
		x.expires = record.ExpiresAt
		x.revision++
	}
	x.mu.Unlock()
	if changed {
		x.signal()
	}
	return nil
}

func (s *Service) startRecordExchange(r *serviceScope) {
	x := r.exchange
	if x == nil {
		return
	}
	launch := func(work func()) {
		r.wg.Add(1)
		go func() {
			defer r.wg.Done()
			defer func() {
				if failure := recover(); failure != nil {
					x.failure(i18n.Errorf("transport.errorRecordExchangeWorkerPanicked", failure))
				}
			}()
			work()
		}()
	}
	launch(func() {
		defer x.close()
		timer := time.NewTimer(0)
		defer timer.Stop()
		for {
			select {
			case <-r.ctx.Done():
				return
			case <-x.addressChanges:
			case <-timer.C:
			}
			delay := time.Duration(policy.Exchange().AddressCheckSeconds) * time.Second
			if err := x.refreshPublication(time.Now()); err != nil {
				if !errors.Is(err, ErrContactsUnavailable) && !errors.Is(err, ErrContactsBusy) {
					x.failure(err)
					return
				}
				delay = time.Second
			}
			timer.Reset(delay)
		}
	})
	launch(x.runExchange)
}

type exchangePeerState struct {
	next             time.Time
	cursor, failures int
	revision         uint64
}

func (x *recordExchangeScope) runExchange() {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	states := make(map[peer.ID]*exchangePeerState)
	cursor := 0
	for {
		select {
		case <-x.r.ctx.Done():
			return
		case <-ticker.C:
		case <-x.wake:
		}
		if !x.allowed() {
			continue
		}
		own, revision := x.current()
		if len(own) == 0 {
			continue
		}
		peers := x.s.Peers()
		active := make(map[peer.ID]bool, len(peers))
		for _, p := range peers {
			id, err := peer.Decode(p.PeerID)
			if err == nil {
				active[id] = true
			}
		}
		for id := range states {
			if !active[id] {
				delete(states, id)
			}
		}
		for offset := 0; offset < len(peers); offset++ {
			index := (cursor + offset) % len(peers)
			id, err := peer.Decode(peers[index].PeerID)
			if err != nil {
				continue
			}
			if peers[index].Family == "internet" && !x.r.gater.rendezvousPeer(id) && !x.r.gater.observationPeer(id) && !x.r.gater.relayPeer(id) && !x.r.gater.mailboxPeer(id) {
				continue
			}
			state := states[id]
			if state == nil {
				state = &exchangePeerState{}
				states[id] = state
			}
			now := time.Now()
			if state.revision == revision && now.Before(state.next) {
				continue
			}
			state.revision = revision
			state.next = now.Add(15 * time.Second)
			cursor = (index + 1) % len(peers)
			next, err := x.exchange(x.r.ctx, id, state.cursor)
			if err == nil {
				state.cursor = next
				state.failures = 0
			} else {
				x.refuse()
				state.failures++
				if state.failures == 1 && !errors.Is(err, ErrExchangeQuota) {
					state.next = now.Add(2 * time.Second)
				}
				if state.failures >= 3 && !errors.Is(err, ErrExchangeQuota) {
					state.next = now.Add(5 * time.Minute)
				}
			}
			break
		}
	}
}

func (r *serviceScope) wakeRecordRouting() {
	select {
	case r.routingWake <- struct{}{}:
	default:
	}
}
