package links

import (
	"context"

	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func (g *lanGater) publicRendezvous() bool {
	return (g.ordinaryLANAllowed() || g.ordinaryWANAllowed()) && g.lighthouse.Has(lighthouse.Rendezvous) && g.publicContext != nil && g.publicContext.Err() == nil
}

func (g *lanGater) publicObservation() bool {
	return (g.ordinaryLANAllowed() || g.ordinaryWANAllowed()) && g.lighthouse.Has(lighthouse.Observation) && g.observationReady.Load() && g.publicContext != nil && g.publicContext.Err() == nil
}

func (g *lanGater) publicRelay() bool {
	return (g.ordinaryLANAllowed() || g.ordinaryWANAllowed()) && g.lighthouse.Has(lighthouse.Relay) && g.relayReady.Load() && g.publicContext != nil && g.publicContext.Err() == nil
}

func (g *lanGater) publicLighthouse() bool {
	return g.publicRendezvous() || g.publicObservation() || g.publicRelay() || g.publicMailbox()
}

func (g *lanGater) publicMailbox() bool {
	ready := g.mailboxReady.Load()
	return (g.ordinaryLANAllowed() || g.ordinaryWANAllowed() || g.mailboxAllowed()) && g.lighthouse.Has(lighthouse.Mailbox) && ready != nil && ready.ready() && g.publicContext != nil && g.publicContext.Err() == nil
}

func (g *lanGater) publishedRoles() []string {
	var roles []string
	if g.publicMailbox() {
		roles = append(roles, lighthouse.Mailbox)
	}
	if g.publicObservation() {
		roles = append(roles, lighthouse.Observation)
	}
	if g.publicRelay() {
		roles = append(roles, lighthouse.Relay)
	}
	if g.publicRendezvous() {
		roles = append(roles, lighthouse.Rendezvous)
	}
	return roles
}

// Called only with the host's own listener/advertisement snapshot, never with a
// network-supplied candidate. Wider listener publication needs this session role.
func (g *lanGater) advertiseOwned(address ma.Multiaddr) bool {
	if g.permits(address) {
		return true
	}
	endpoint, _, direct := policy.DirectEndpoint(address)
	return g.publicLighthouse() && direct && endpoint.Addr().IsGlobalUnicast()
}

func (g *lanGater) connectionCapacity() int {
	if g.connectionLimit == policy.LighthouseConnections {
		return policy.LighthouseConnections
	}
	return MaxConnections
}

func (g *lanGater) peerCapacity() int {
	if g.connectionLimit == policy.LighthouseConnections {
		return policy.LighthouseConnections
	}
	return maxPeers
}

// Permission to offer a public directory is not personal-message permission.
func (g *lanGater) privateConnectionAllowed(id peer.ID, address ma.Multiaddr, local ...ma.Multiaddr) bool {
	if _, _, circuit := policy.CircuitEndpoint(address); circuit {
		if owner := g.relayClient.Load(); owner != nil {
			if session := owner.circuit(id, address); session != nil {
				return session.ordinaryAllowed()
			}
		}
		return false
	}
	if source := g.establishedNativeSource(address, local...); source != nil {
		if source.callback != nil {
			return false
		}
		if ingress := source.personalSource(); ingress != nil && source.native.Load().id == id {
			return ingress.personal && g.nativeSourcePolicy(source)
		}
	}
	if session := g.outgoingSession(address); session != nil && session.id == id {
		if source := session.source.Load(); source != nil && source.native.Load() != nil {
			return g.nativeSourcePolicy(source) && session.check() == nil
		}
	}
	if g.permits(address) {
		if !g.ordinaryLANAllowed() {
			return false
		}
	} else if !g.ordinaryWANAllowed() {
		return false
	}
	if g.permits(address) {
		return g.permitsRoute(address)
	}
	if !g.permitsWAN(address) {
		return false
	}
	if session := g.outgoingSession(address); session != nil && session.id == id && session.source.Load() != nil && session.check() == nil {
		return true
	}
	source := g.incomingPeer(id, address)
	return source != nil && source.personal
}

// Automatic signed-record routing may discover a directory client and open a
// reciprocal socket. That socket is not the operator's private-message choice.
// Existing explicit seed approval and current contact/Send choices still apply.
func (g *lanGater) privateReceptionAllowed(id peer.ID, address ma.Multiaddr, local ...ma.Multiaddr) bool {
	if _, _, circuit := policy.CircuitEndpoint(address); circuit {
		owner := g.relayClient.Load()
		if owner == nil {
			return false
		}
		session := owner.circuit(id, address)
		if session == nil || !session.ordinaryAllowed() {
			return false
		}
		g.mu.Lock()
		incoming := g.incoming[id]
		g.mu.Unlock()
		if incoming != nil && incoming.personal && incoming.ctx.Err() == nil && (g.incomingChoice == nil || g.incomingChoice(incoming.public)) {
			return true
		}
		return !session.incoming && (session.proof.Source == dialApprovedSeed || g.incomingChoice != nil && g.incomingChoice(session.proof.PublicKey))
	}
	if source := g.establishedNativeSource(address, local...); source != nil {
		if source.callback != nil {
			return false
		}
		if ingress := source.personalSource(); ingress != nil && source.native.Load().id == id {
			return ingress.personal && g.nativeSourcePolicy(source)
		}
	}
	if session := g.outgoingSession(address); session != nil && session.id == id {
		if source := session.source.Load(); source != nil && source.native.Load() != nil {
			proof := session.lease.proof
			return g.nativeSourcePolicy(source) && session.check() == nil && (proof.Source == dialApprovedSeed || g.incomingChoice != nil && g.incomingChoice(proof.PublicKey))
		}
	}
	if g.permits(address) {
		if !g.ordinaryLANAllowed() {
			return false
		}
	} else if !g.ordinaryWANAllowed() {
		return false
	}
	if g.permits(address) {
		return g.permitsRoute(address)
	}
	if !g.permitsWAN(address) {
		return false
	}
	if source := g.incomingPeer(id, address); source != nil && source.personal {
		return true
	}
	if session := g.outgoingSession(address); session != nil && session.id == id && session.source.Load() != nil && session.check() == nil {
		proof := session.lease.proof
		return proof.Source == dialApprovedSeed || g.incomingChoice != nil && g.incomingChoice(proof.PublicKey)
	}
	return false
}

func (g *lanGater) incomingConnectionContext(id peer.ID, address ma.Multiaddr) context.Context {
	if source := g.observationIncoming(id, address); source != nil {
		return source
	}
	if source := g.incomingPeer(id, address); source != nil {
		return source.ctx
	}
	endpoint, _, direct := policy.DirectEndpoint(address)
	if direct && endpoint.Addr().IsGlobalUnicast() && g.publicWANAllowed() && g.outgoingSession(address) == nil {
		return g.publicContext
	}
	return nil
}

func (g *lanGater) rendezvousPeer(id peer.ID) bool {
	return g.lighthousePeer(id, false)
}

func (g *lanGater) observationPeer(id peer.ID) bool {
	return g.lighthousePeer(id, true)
}

func (g *lanGater) relayPeer(id peer.ID) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, session := range g.outgoing {
		if session.id == id && session.lease.proof.Relay && session.established.Load() && session.source.Load() != nil && !g.controlOnlySource(session.source.Load()) && session.check() == nil {
			return true
		}
	}
	return false
}

func (g *lanGater) lighthousePeer(id peer.ID, observation bool) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, session := range g.outgoing {
		role := session.lease.proof.Rendezvous
		if observation {
			role = session.lease.proof.Observation
		}
		if session.id == id && role && session.source.Load() != nil && !g.controlOnlySource(session.source.Load()) && session.check() == nil {
			return true
		}
	}
	return false
}

func (s *Service) captureLighthouse() lighthouse.Grant {
	if s.opts.Lighthouse == nil {
		return lighthouse.Grant{}
	}
	return s.opts.Lighthouse.Capture()
}

// LighthouseSnapshot reads only session and Run-owned facts, without store or
// network I/O. An accepted choice alone cannot report an active public service.
func (s *Service) LighthouseSnapshot() lighthouse.Snapshot {
	wanted := s.captureLighthouse()
	counts := s.opts.Connections.Snapshot()
	result := lighthouse.Snapshot{Role: lighthouse.Rendezvous, Roles: []string{}, ActiveRoles: []string{}, Observation: lighthouse.AddressObservation{State: "unknown"}, Enabled: wanted.Enabled(), Generation: wanted.Generation,
		ConnectionLimit: s.opts.Connections.Limit(), Connections: counts.Total, WANConnections: counts.PeerInternet}
	result.Roles = append(result.Roles, wanted.Roles...)
	result.WANAllowed = s.opts.AllowWAN != nil && s.opts.AllowWAN()
	result.MailboxWANAllowed = result.WANAllowed || s.opts.AllowMailbox != nil && s.opts.AllowMailbox()
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.scope
	if r == nil || r.ctx.Err() != nil {
		return result
	}
	result.MailboxAvailable = r.gater.publicMailbox()
	if r.relayClient != nil {
		result.RelayClient = r.relayClient.snapshot()
	}
	if r.holePunch != nil {
		result.ConnectionUpgrades = r.holePunch.snapshot()
	}
	if r.exchange == nil || s.opts.Lighthouse == nil {
		return result
	}
	result.Available = true
	if r.observation != nil {
		result.Observation = r.observation.snapshot()
	}
	if r.relay != nil {
		result.Relay = r.relay.snapshot()
	}
	result.Records = r.exchange.snapshot()
	if r.gater.publicLighthouse() && wanted.Generation == r.gater.lighthouse.Generation && result.Records.Available {
		result.Active = true
		result.ActiveGeneration = r.gater.lighthouse.Generation
		result.ActiveRoles = r.gater.publishedRoles()
	}
	return result
}

// LocalRecord returns the exact live self publication. A stopped permission
// epoch cannot turn its old signed role claim into a new invitation.
func (s *Service) LocalRecord(ctx context.Context) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.scope
	if r == nil || r.ctx.Err() != nil || r.exchange == nil {
		return nil, ErrContactsUnavailable
	}
	wire, _ := r.exchange.current()
	if len(wire) == 0 {
		return nil, ErrContactsUnavailable
	}
	return wire, nil
}
