package links

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/policy"
)

type incomingSource interface {
	IncomingAllowed(string) bool
	AuthorizePeerRecordFor(context.Context, context.Context, []byte, time.Time) (context.Context, context.CancelFunc, error)
}

type incomingAuthorization struct {
	recordID string
	ctx      context.Context
	cancel   context.CancelFunc
	ips      map[netip.Addr]bool
}

// Only the existing record-router owner refreshes this bounded snapshot.
// Stored records alone never populate it; a current-session action is required.
func (s *Service) refreshIngress(ctx context.Context, scope *serviceScope, wires [][]byte, now time.Time) error {
	if s.opts.AllowWAN == nil {
		return nil
	}
	if !s.opts.AllowWAN() {
		scope.gater.closeIngress()
		return nil
	}
	source, ok := s.opts.Records.(incomingSource)
	if !ok {
		return nil
	}
	if len(wires) > addressbook.MaxRecords {
		return addressbook.ErrRecord
	}
	g := scope.gater
	g.mu.Lock()
	previous := g.incoming
	g.mu.Unlock()
	next := make(map[peer.ID]*incomingAuthorization)
	for _, wire := range wires {
		info, proof, _, err := recordIntroduction(wire, now)
		if err != nil || info.ID == scope.localID || !source.IncomingAllowed(proof.PublicKey) {
			continue
		}
		if old := previous[info.ID]; old != nil && old.recordID == proof.RecordID && old.ctx.Err() == nil {
			next[info.ID] = old
			continue
		}
		ips := make(map[netip.Addr]bool)
		hasCircuit := false
		for _, address := range info.Addrs {
			_, _, circuit := policy.CircuitEndpoint(address)
			hasCircuit = hasCircuit || circuit
			endpoint, _, valid := policy.DirectEndpoint(address)
			if valid && endpoint.Addr().IsGlobalUnicast() {
				ips[endpoint.Addr()] = true
			}
		}
		if len(ips) == 0 && !hasCircuit {
			continue
		}
		lease, cancel, err := source.AuthorizePeerRecordFor(ctx, scope.ctx, wire, now)
		if err != nil {
			if errors.Is(err, addressbook.ErrRecord) || errors.Is(err, addressbook.ErrExpired) {
				continue // A committed record update superseded this read snapshot.
			}
			for id, added := range next {
				if added != previous[id] {
					added.cancel()
				}
			}
			return err
		}
		next[info.ID] = &incomingAuthorization{recordID: proof.RecordID, ctx: lease, cancel: cancel, ips: ips}
	}
	g.mu.Lock()
	g.incoming = next
	g.incomingByIP = make(map[netip.Addr][]*incomingAuthorization)
	for _, source := range next {
		for ip := range source.ips {
			g.incomingByIP[ip] = append(g.incomingByIP[ip], source)
		}
	}
	g.mu.Unlock()
	for id, old := range previous {
		if old != next[id] {
			old.cancel()
		}
	}
	return nil
}

func (g *lanGater) closeIngress() {
	g.mu.Lock()
	previous := g.incoming
	g.incoming, g.incomingByIP = nil, nil
	g.mu.Unlock()
	for _, source := range previous {
		source.cancel()
	}
}

func (g *lanGater) permitsWAN(address ma.Multiaddr) bool {
	endpoint, _, valid := policy.DirectEndpoint(address)
	return valid && endpoint.Addr().IsGlobalUnicast() && g.allowWAN != nil && g.allowWAN()
}

func (g *lanGater) connectionFamily(address ma.Multiaddr) string {
	if g.permits(address) {
		return "beacon"
	}
	return "internet" // Unknown wider topology cannot bypass Internet-only policy.
}

func (g *lanGater) permitsRoute(address ma.Multiaddr) bool {
	if _, _, circuit := policy.CircuitEndpoint(address); circuit {
		owner := g.relayClient.Load()
		// A nearby first hop does not establish the relayed peer's topology.
		return g.allowWAN != nil && g.allowWAN() && owner != nil && (owner.source(address, false) != nil || owner.source(address, true) != nil)
	}
	if g.permits(address) {
		return g.allowOutbound == nil || g.allowOutbound()
	}
	return g.permitsWAN(address)
}

func (g *lanGater) incomingIP(ip netip.Addr) bool {
	if g.allowWAN == nil || !g.allowWAN() {
		return false
	}
	if ip.IsGlobalUnicast() && g.publicLighthouse() {
		return true
	}
	if g.callbackForIP(ip) != nil {
		return true
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, source := range g.incomingByIP[ip] {
		if source.ctx.Err() == nil && source.ips[ip] {
			return true
		}
	}
	return false
}

func (g *lanGater) incomingPeer(id peer.ID, address ma.Multiaddr) *incomingAuthorization {
	if !g.permitsWAN(address) {
		return nil
	}
	endpoint, _, valid := policy.DirectEndpoint(address)
	if !valid {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	source := g.incoming[id]
	if source != nil && source.ctx.Err() == nil && source.ips[endpoint.Addr()] {
		return source
	}
	return nil
}
