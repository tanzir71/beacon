package links

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
)

// One original observation window, owned by its existing admitted socket. It
// never refreshes itself or grants a private/application protocol permission.
type nativeObservationBootstrap struct {
	ctx        context.Context
	epoch      context.Context
	cancel     context.CancelFunc
	stopEpoch  func() bool
	stopExpiry func() bool
	confirmed  atomic.Bool
	once       sync.Once
}

func (b *nativeObservationBootstrap) close() {
	if b == nil {
		return
	}
	b.once.Do(func() { b.stopExpiry(); b.stopEpoch(); b.cancel() })
}

func (b *nativeObservationBootstrap) confirm() {
	if b != nil && b.ctx.Err() == nil && b.epoch.Err() == nil {
		b.confirmed.Store(true)
		b.close()
	}
}

func (g *lanGater) bootstrapAuthority(proof dialProvenance, address ma.Multiaddr, now time.Time) (context.Context, time.Time) {
	if g.allowWAN == nil || g.ordinaryWANAllowed() || !(g.ordinaryLANAllowed() || g.mailboxAllowed()) || proof.Source != dialApprovedSeed || !proof.Observation {
		return nil, time.Time{}
	}
	lists := g.topologyLists.Load()
	if lists == nil {
		return nil, time.Time{}
	}
	for _, authority := range lists.authorities {
		if epoch, until := authority.ObservationBootstrap(proof.SeedListKey, proof.RecordID, proof.PublicKey, address, now); epoch != nil {
			return epoch, until
		}
	}
	return nil, time.Time{}
}

func (s *peerDialSession) bindObservationBootstrap() {
	now := time.Now()
	epoch, until := s.g.bootstrapAuthority(s.lease.proof, s.address, now)
	if epoch == nil {
		return
	}
	if maximum := now.Add(requestTimeout); maximum.Before(until) {
		until = maximum
	}
	ctx, cancel := context.WithDeadline(s.ctx, until)
	b := &nativeObservationBootstrap{ctx: ctx, epoch: epoch, cancel: cancel}
	b.stopEpoch = context.AfterFunc(epoch, cancel)
	b.stopExpiry = context.AfterFunc(ctx, func() {
		if !b.confirmed.Load() {
			s.cancel()
		}
	})
	s.bootstrap = b
}

func (g *lanGater) controlOnlySource(source *peerSocketSource) bool {
	return source != nil && source.bootstrap != nil && !g.ordinaryWANAllowed() && !g.nativeSourceIsBeacon(source)
}

func (g *lanGater) controlOnlyPeer(id peer.ID, address ma.Multiaddr) bool {
	if session := g.outgoingSession(address); session != nil && session.id == id {
		return g.controlOnlySource(session.source.Load())
	}
	return false
}

func (g *lanGater) nativeTransportAllowed(source *peerSocketSource) bool {
	if source == nil || source.ctx.Err() != nil {
		return false
	}
	if source.publicControl {
		if source.personal.Load() != nil {
			return g.nativeSourcePolicy(source)
		}
		return g.publicWANAllowed()
	}
	if source.callback != nil {
		return g.callbackModeAllowed(source.callback, source.localIP)
	}
	if source.bootstrap == nil {
		return g.nativeSourcePolicy(source) || source.restricted && g.mailboxAllowed()
	}
	if source.bootstrap.epoch.Err() != nil {
		return false
	}
	known := g.nativeSourceIsBeacon(source)
	if g.ordinaryWANAllowed() || known {
		source.bootstrap.confirm()
		return g.nativeSourcePolicy(source) || source.restricted && g.mailboxAllowed() || known && (g.ordinaryLANAllowed() || g.mailboxAllowed())
	}
	return !source.bootstrap.confirmed.Load() && source.bootstrap.ctx.Err() == nil && (g.ordinaryLANAllowed() || g.mailboxAllowed())
}

// Wait only for the maintained Identify owner on an already connected socket.
// No probe, worker, stored clock, deadline extension or dial is created here.
func (r *serviceScope) awaitObservationBootstrap(ctx context.Context, id peer.ID) error {
	for _, conn := range r.h.Network().ConnsToPeer(id) {
		session := r.gater.outgoingSession(conn.RemoteMultiaddr())
		if session == nil || session.id != id || session.bootstrap == nil {
			continue
		}
		source := session.source.Load()
		if source == nil {
			return ErrNoIntroduction
		}
		tick := time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
		for r.gater.controlOnlySource(source) {
			if conn.IsClosed() || source.ctx.Err() != nil {
				return ErrDialPolicy
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-session.bootstrap.ctx.Done():
				if !r.gater.controlOnlySource(source) {
					return nil
				}
				return ErrDialPolicy
			case <-tick.C:
			}
		}
		session.bootstrap.confirm()
	}
	return nil
}
