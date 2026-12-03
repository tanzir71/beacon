package links

import (
	"net/netip"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/links/reach"
)

// refreshReachAuthorities runs in the existing signed-seed routing worker, even
// when all introductions are already connected. Snapshot reads never open the
// book, verify signatures, dial, resolve or start another observation worker.
func (r *serviceScope) refreshReachAuthorities(routes []addressbook.SeedRoute, now time.Time) {
	seen := make(map[*addressbook.SeedReachAuthority]bool)
	var authorities []*addressbook.SeedReachAuthority
	for _, route := range routes {
		if authority := route.ReachAuthority(now); authority != nil && !seen[authority] {
			if len(authorities) == addressbook.MaxSeedLists {
				break
			}
			seen[authority] = true
			authorities = append(authorities, authority)
		}
	}
	r.mu.Lock()
	r.reachLists = authorities
	r.mu.Unlock()
	previous := r.gater.topologyLists.Load()
	changed := previous == nil || len(previous.authorities) != len(authorities)
	if !changed {
		for index, authority := range authorities {
			if previous.authorities[index].Context(now) != authority.Context(now) {
				changed = true
				break
			}
		}
	}
	r.gater.topologyLists.Store(&nativeTopologyLists{authorities: authorities})
	if changed {
		select {
		case r.routingWake <- struct{}{}:
		default:
		}
	}
}

type reachAnchor struct {
	public  string
	address ma.Multiaddr
	ip      netip.Addr
	localIP netip.Addr
	until   time.Time
}

func (r *serviceScope) classifyReachLocked(public string, address ma.Multiaddr, anchor *reachAnchor, now time.Time, peerID ...string) (reach.Scope, time.Time) {
	if anchor == nil {
		return "", time.Time{}
	}
	var classified string
	conflict := false
	bound := anchor.until
	for _, authority := range r.reachLists {
		value, expires := authority.Classify(public, address, anchor.public, anchor.address, anchor.ip, now)
		if _, _, circuit := policy.CircuitEndpoint(address); circuit && len(peerID) == 1 {
			value, expires = authority.ClassifyCircuit(public, peerID[0], address, anchor.public, anchor.address, anchor.ip, now)
		}
		if value == "" {
			continue
		}
		conflict = conflict || classified != "" && classified != value
		classified = value
		if expires.Before(bound) {
			bound = expires
		}
	}
	if conflict || classified == "" {
		return "", time.Time{}
	}
	return reach.Scope(classified), bound
}

// reachAnchorLocked uses the maintained Identify observation, bound to the
// exact live introduced observer. TCP's endpoint cannot migrate on a socket:
// a fresh Beacon answer on that same connection can sustain its address claim.
// QUIC requires a fresh Identify because a connection can migrate between IPs.
func (r *serviceScope) reachAnchorLocked(observed *identifiedObservation, live map[string]network.Conn, now time.Time) *reachAnchor {
	if observed == nil || observed.source == nil || observed.source.ctx.Err() != nil || observed.conn == nil || live[observed.conn.ID()] == nil {
		return nil
	}
	conn := live[observed.conn.ID()]
	source := r.gater.observationSourceAt(conn.RemotePeer(), conn.RemoteMultiaddr())
	if source == nil || source.ctx != observed.source.ctx || source.public != observed.source.public {
		return nil
	}
	endpoint, _, valid := policy.DirectEndpoint(observed.address)
	local, _, localValid := policy.DirectEndpoint(conn.LocalMultiaddr())
	_, transport, direct := policy.DirectEndpoint(conn.RemoteMultiaddr())
	if !valid || !localValid || !direct || !endpoint.Addr().IsGlobalUnicast() || observed.at.After(now.Add(5*time.Second)) {
		return nil
	}
	at := observed.at
	if transport == ma.P_TCP {
		if answer, ok := r.observed[conn.ID()]; ok && answer.LastSeen.After(at) && !answer.LastSeen.After(now.Add(5*time.Second)) {
			at = answer.LastSeen
		}
	}
	if at.IsZero() || now.Sub(at) >= reach.FreshFor {
		return nil
	}
	return &reachAnchor{source.public, conn.RemoteMultiaddr(), endpoint.Addr(), local.Addr(), at.Add(reach.FreshFor)}
}

// ReachSnapshot captures actual fresh protocol answers per live connection,
// retaining separate transports. An approved list alone, self-claimed bucket,
// transport handshake or a nearby relay's first hop cannot establish reach.
func (s *Service) ReachSnapshot() reach.Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	r := s.scope
	if r == nil || r.ctx.Err() != nil {
		return reach.Infer(now, reach.Coverage{}, nil)
	}
	var identified *identifiedObservation
	if r.observation != nil {
		r.observation.mu.Lock()
		if value := r.observation.identified; value != nil && r.observation.ctx.Err() == nil {
			copy := *value
			identified = &copy
		}
		r.observation.mu.Unlock()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	live := make(map[string]network.Conn)
	for _, conn := range r.h.Network().Conns() {
		if !conn.IsClosed() && r.gater.connectionAllowed(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr()) {
			live[conn.ID()] = conn
		}
	}
	anchor := r.reachAnchorLocked(identified, live, now)
	coverage := reach.Coverage{LAN: true, Contacts: s.opts.AllowWAN != nil, Lighthouses: r.observation != nil && len(r.reachLists) > 0}
	observations := make([]reach.Observation, 0, len(r.observed))
	type pathKey struct {
		public    string
		transport reach.Transport
	}
	answered := make(map[pathKey]bool)
	domestic443 := make(map[string]map[netip.Addr]bool)
	until := now.Add(reach.FreshFor)
	for id, answer := range r.observed {
		conn := live[id]
		if conn == nil || now.Sub(answer.LastSeen) >= reach.FreshFor {
			continue
		}
		address := conn.RemoteMultiaddr()
		endpoint, protocol, direct := policy.DirectEndpoint(address)
		scope, source, transport := reach.Scope(""), reach.Contact, reach.TCP
		if direct && r.gater.permits(address) {
			scope, transport = reach.ScopeLAN, reach.LANStream
		} else if direct {
			if protocol == ma.P_QUIC_V1 {
				transport = reach.QUIC
			} else if endpoint.Port() == 443 {
				transport = reach.TCP443
			}
			local, _, localValid := policy.DirectEndpoint(conn.LocalMultiaddr())
			if anchor != nil && localValid && local.Addr() == anchor.localIP {
				if classified, bound := r.classifyReachLocked(answer.NostrPublicKey, address, anchor, now); classified != "" {
					scope, source = classified, reach.Lighthouse
					if bound.Before(until) {
						until = bound
					}
				}
			}
		} else if _, _, circuit := policy.CircuitEndpoint(address); circuit {
			transport = reach.Circuit
			if anchor != nil && r.relayClient != nil {
				if session := r.relayClient.circuit(conn.RemotePeer(), address); session != nil {
					local, _, valid := policy.DirectEndpoint(session.source.conn.LocalMultiaddr())
					if r.gater.permits(session.source.conn.RemoteMultiaddr()) || valid && local.Addr() == anchor.localIP {
						if classified, bound := r.classifyReachLocked(answer.NostrPublicKey, session.topologyAddress, anchor, now, conn.RemotePeer().String()); classified != "" {
							scope, source = classified, reach.Lighthouse
							if bound.Before(until) {
								until = bound
							}
						}
					}
				}
			}
		}
		observations = append(observations, reach.Observation{Target: answer.NostrPublicKey, Source: source, Scope: scope, Transport: transport, Answered: true, At: answer.LastSeen})
		answered[pathKey{answer.NostrPublicKey, transport}] = true
		if source == reach.Lighthouse && scope == reach.Domestic && transport == reach.TCP443 {
			if domestic443[answer.NostrPublicKey] == nil {
				domestic443[answer.NostrPublicKey] = make(map[netip.Addr]bool)
			}
			domestic443[answer.NostrPublicKey][endpoint.Addr()] = true
		}
	}
	for _, failure := range r.gater.reachFailureSnapshot(now) {
		public, _, expires := failure.authority.Observation(now)
		endpoint, protocol, direct := policy.DirectEndpoint(failure.address)
		if public == "" || !direct || !domestic443[public][endpoint.Addr()] || !r.gater.introducedRoute(failure.proof, failure.address) {
			continue
		}
		transport := reach.TCP
		if protocol == ma.P_QUIC_V1 {
			transport = reach.QUIC
		} else if endpoint.Port() == 443 {
			continue
		}
		// A failed port cannot erase a still-live answer on another port of
		// the same transport class, even if that failure happened later.
		if answered[pathKey{public, transport}] {
			continue
		}
		scope, bound := r.classifyReachLocked(public, failure.address, anchor, now)
		if scope != reach.Domestic {
			continue
		}
		if expires.Before(until) {
			until = expires
		}
		if bound.Before(until) {
			until = bound
		}
		observations = append(observations, reach.Observation{Target: public, Source: reach.Lighthouse, Scope: scope, Transport: transport, At: failure.at})
	}
	result := reach.Infer(now, coverage, observations)
	result.ValidUntil = min(result.ValidUntil, until.Unix())
	return result
}
