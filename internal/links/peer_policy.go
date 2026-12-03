package links

import (
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
)

// RefreshPolicy only wakes existing Run owners. Native socket cleanup never
// runs in the caller (including the drill's no-I/O policy callback).
func (s *Service) RefreshPolicy() {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.scope
	if r == nil || r.ctx.Err() != nil {
		return
	}
	for _, wake := range []chan struct{}{r.policyWake, r.routingWake, r.seedRoutingWake} {
		select {
		case wake <- struct{}{}:
		default:
		}
	}
	if r.routerMapping != nil {
		r.routerMapping.signal()
	}
}

func (s *Service) startPeerPolicy(r *serviceScope) {
	if r.gater.allowWAN == nil && r.gater.allowMailbox == nil && r.gater.allowOutbound == nil {
		return
	}
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		defer func() {
			if recover() != nil && r.ctx.Err() == nil {
				select {
				case r.failures <- i18n.Errorf("transport.errorLinksPolicyWorkerPanicked"):
				default:
				}
			}
		}()
		// The explicit wake handles application changes immediately. A bounded
		// local recheck also covers standalone owners with live policy callbacks.
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-r.ctx.Done():
				return
			case <-r.policyWake:
			case <-tick.C:
			}
			if !r.gater.anyWANAllowed() && !r.gater.ordinaryLANAllowed() {
				r.gater.retireWAN()
			}
			for _, conn := range r.h.Network().Conns() {
				if !r.gater.connectionAllowed(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr()) {
					_ = conn.Close()
				}
			}
		}
	}()
}

func (g *lanGater) retireWAN() {
	g.mu.Lock()
	var cancel []func()
	if g.observationCallback != nil {
		cancel = append(cancel, g.observationCallback.cancel)
	}
	for _, session := range g.outgoing {
		cancel = append(cancel, session.cancel)
	}
	for _, accepted := range g.acceptedTCP {
		cancel = append(cancel, accepted.guard.cancel)
	}
	for _, session := range g.incomingQUIC {
		cancel = append(cancel, session.source.cancel)
	}
	for _, source := range g.incoming {
		cancel = append(cancel, source.cancel)
	}
	g.mu.Unlock()
	// Cancellation interrupts byte waits before Close joins native I/O. Maps
	// and SDK resource scopes stay owned until their actual cleanup callbacks.
	for _, stop := range cancel {
		stop()
	}
	if relay := g.relayClient.Load(); relay != nil {
		relay.retireCircuits()
	}
}
