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
	id       peer.ID
	recordID string
	ctx      context.Context
	cancel   context.CancelFunc
	ips      map[netip.Addr]bool
	circuits []ma.Multiaddr
	mailbox  bool
	relay    bool
	personal bool
	public   string
}

// Only the existing record-router owner refreshes this bounded snapshot.
// Stored records alone never populate it; a current-session action is required.
func (s *Service) refreshIngress(ctx context.Context, scope *serviceScope, wires [][]byte, now time.Time) error {
	if s.opts.AllowWAN == nil && s.opts.AllowMailbox == nil {
		return nil
	}
	if !scope.gater.anyWANAllowed() && !scope.gater.ordinaryLANAllowed() {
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
		if err != nil || info.ID == scope.localID {
			continue
		}
		personal := source.IncomingAllowed(proof.PublicKey)
		ips := make(map[netip.Addr]bool)
		var circuits []ma.Multiaddr
		hasCircuit := false
		for _, address := range info.Addrs {
			_, _, circuit := policy.CircuitEndpoint(address)
			hasCircuit = hasCircuit || circuit
			if circuit {
				circuits = append(circuits, address)
			}
			endpoint, _, valid := policy.DirectEndpoint(address)
			if valid && (endpoint.Addr().IsGlobalUnicast() || restrictedRole(proof) && g.mailboxAllowed() && g.permits(address)) {
				ips[endpoint.Addr()] = true
			}
		}
		if len(ips) == 0 && !hasCircuit {
			continue
		}
		candidate := &incomingAuthorization{id: info.ID, recordID: proof.RecordID, ips: ips, circuits: circuits, mailbox: proof.Mailbox, relay: proof.Relay, personal: personal, public: proof.PublicKey}
		permitted := personal && hasCircuit && g.ordinaryWANAllowed()
		for _, address := range circuits {
			permitted = permitted || personal && g.introducedRoute(proof, address)
		}
		for ip := range ips {
			permitted = permitted || g.incomingOrdinaryAllowed(candidate, ip)
		}
		if !(permitted || restrictedRole(proof) && g.mailboxAllowed()) {
			continue
		}
		if old := previous[info.ID]; old != nil && old.recordID == proof.RecordID && old.personal == personal && old.ctx.Err() == nil {
			next[info.ID] = old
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
		candidate.ctx, candidate.cancel = lease, cancel
		next[info.ID] = candidate
	}
	g.mu.Lock()
	g.incoming = next
	g.incomingByIP = make(map[netip.Addr][]*incomingAuthorization)
	for _, source := range next {
		for ip := range source.ips {
			g.incomingByIP[ip] = append(g.incomingByIP[ip], source)
		}
	}
	var acceptedSources []*peerSocketSource
	for _, accepted := range g.acceptedTCP {
		acceptedSources = append(acceptedSources, accepted.source.Load())
	}
	for _, accepted := range g.incomingQUIC {
		acceptedSources = append(acceptedSources, &accepted.source)
	}
	g.mu.Unlock()
	for _, accepted := range acceptedSources {
		g.handoffPersonalSource(accepted)
	}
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

func (g *lanGater) connectionFamily(id peer.ID, address, local ma.Multiaddr) string {
	if _, _, circuit := policy.CircuitEndpoint(address); circuit {
		if owner := g.relayClient.Load(); owner != nil {
			if session := owner.circuit(id, address); session != nil && session.beaconPath() {
				return "beacon"
			}
		}
		return "internet"
	}
	if g.permits(address) {
		return "beacon"
	}
	if source := g.establishedNativeSource(address, local); source != nil && source.native.Load().id == id && source.native.Load().conn.LocalMultiaddr().Equal(local) && g.nativeSourceIsBeacon(source) {
		return "beacon"
	}
	return "internet" // Unknown wider topology cannot bypass Internet-only policy.
}

func (g *lanGater) permitsRoute(address ma.Multiaddr, local ...ma.Multiaddr) bool {
	if _, _, circuit := policy.CircuitEndpoint(address); circuit {
		owner := g.relayClient.Load()
		// This admits only the independently owned relay transport. The signed
		// destination and secured circuit policy must separately admit app data.
		return owner != nil && owner.allowed() && (owner.source(address, false) != nil || owner.source(address, true) != nil)
	}
	if g.permits(address) {
		return g.ordinaryLANAllowed() || g.mailboxRoute(address)
	}
	if source := g.establishedNativeSource(address, local...); source != nil {
		if source.callback != nil {
			return false
		}
		return !g.controlOnlySource(source) && g.nativeTransportAllowed(source)
	}
	if g.publicControlRoute(address) {
		return true
	}
	if session := g.outgoingSession(address); session != nil && session.pending != nil {
		return session.check() == nil
	}
	if session := g.outgoingSession(address); session != nil && session.bootstrap != nil {
		if source := session.source.Load(); source == nil || source.native.Load() == nil {
			return session.check() == nil // Raw connection phase, before SDK handoff.
		}
	}
	return g.permitsWAN(address) || g.mailboxRoute(address)
}

func (g *lanGater) incomingIP(ip netip.Addr) bool {
	if g.mailboxIPAllowed(ip) {
		return true
	}
	if ip.IsGlobalUnicast() && g.publicWANAllowed() {
		return true
	}
	if callback := g.callbackForIP(ip); callback != nil && g.callbackModeAllowed(callback) {
		return true
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, source := range g.incomingByIP[ip] {
		if g.incomingOrdinaryAllowed(source, ip) {
			return true
		}
	}
	return false
}

func (g *lanGater) incomingPeer(id peer.ID, address ma.Multiaddr) *incomingAuthorization {
	endpoint, _, valid := policy.DirectEndpoint(address)
	if !valid {
		return nil
	}
	g.mu.Lock()
	source := g.incoming[id]
	g.mu.Unlock()
	if source != nil && source.ctx.Err() == nil && source.ips[endpoint.Addr()] && (g.incomingOrdinaryAllowed(source, endpoint.Addr()) || (source.mailbox || source.relay) && g.mailboxAllowed()) {
		return source
	}
	return nil
}
