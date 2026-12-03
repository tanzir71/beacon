package links

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"fiatjaf.com/nostr"
	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/policy"
)

const (
	dialExplicit     = "explicit-user"
	dialLANDiscovery = "lan-discovery"
	dialSignedRecord = "signed-peer-record"
	dialApprovedSeed = "approved-seed"
)

// ErrNoIntroduction is returned before transport I/O for missing/stale authority.
var ErrNoIntroduction = i18n.Errorf("transport.errorDialNeedsIntroduction")

// ErrDialPolicy means the current delivery setting refuses new transport I/O.
var ErrDialPolicy = i18n.Errorf("transport.errorDialPolicyDenied")

type dialProvenance struct {
	Source      string
	RecordID    string
	PublicKey   string
	PeerID      string
	SeedListKey string
	Rendezvous  bool
	Observation bool
	Relay       bool
	Mailbox     bool
}

type provenanceKey struct{}

func seedProvenance(route addressbook.SeedRoute) dialProvenance {
	return dialProvenance{Source: dialApprovedSeed, RecordID: route.Digest, PublicKey: route.Entry.PublicKey, PeerID: route.Entry.PeerID, SeedListKey: route.ListKey,
		Rendezvous: slices.Contains(route.Entry.Roles, "rendezvous"), Observation: slices.Contains(route.Entry.Roles, "observation"),
		Relay: slices.Contains(route.Entry.Roles, "relay"), Mailbox: slices.Contains(route.Entry.Roles, "mailbox")}
}

func dialProvenanceFromContext(ctx context.Context) (dialProvenance, bool) {
	proof, ok := ctx.Value(provenanceKey{}).(dialProvenance)
	return proof, ok
}

type dialAuthorization struct {
	ctx       context.Context
	cancel    context.CancelFunc
	addresses map[string]struct{}
	proof     dialProvenance
	expires   time.Time
	approval  context.Context
	receipt   *addressbook.DialReservation
}

func recordIntroduction(wire []byte, now time.Time) (peer.AddrInfo, dialProvenance, time.Time, error) {
	r, err := addressbook.Verify(wire, now)
	if err != nil {
		return peer.AddrInfo{}, dialProvenance{}, time.Time{}, err
	}
	var event nostr.Event
	if json.Unmarshal(wire, &event) != nil {
		return peer.AddrInfo{}, dialProvenance{}, time.Time{}, addressbook.ErrRecord
	}
	id, err := peer.Decode(r.PeerID)
	if err != nil {
		return peer.AddrInfo{}, dialProvenance{}, time.Time{}, addressbook.ErrRecord
	}
	info := peer.AddrInfo{ID: id}
	for _, text := range r.Addresses {
		addr, err := ma.NewMultiaddr(text)
		if err != nil {
			return peer.AddrInfo{}, dialProvenance{}, time.Time{}, addressbook.ErrRecord
		}
		endpoint, _ := ma.SplitLast(addr)
		info.Addrs = append(info.Addrs, endpoint)
	}
	return info, dialProvenance{Source: dialSignedRecord, RecordID: event.ID.Hex(), PublicKey: r.PublicKey, PeerID: r.PeerID, Rendezvous: slices.Contains(r.Roles, "rendezvous"), Observation: slices.Contains(r.Roles, "observation"), Relay: slices.Contains(r.Roles, "relay"), Mailbox: slices.Contains(r.Roles, "mailbox")}, time.Unix(r.ExpiresAt, 0), nil
}

// authorize creates a scoped, exact-peer/exact-address lease. No string tag can
// authorize record traffic: the complete SDK signature and binding are checked.
// Wider routes require an exact signed-record or approved-seed reservation and
// current WAN policy. Untrusted sources remain LAN-only; DNS is always refused.
func (g *lanGater) authorize(ctx context.Context, info peer.AddrInfo, source string, wire []byte, receipts ...*addressbook.DialReservation) (func(), error) {
	if ctx.Err() != nil || info.ID.Validate() != nil || len(info.ID.String()) > maxPeerIDLength || len(info.Addrs) == 0 || len(info.Addrs) > maxAddresses {
		return nil, ErrNoIntroduction
	}
	proof := dialProvenance{Source: source}
	var expires time.Time
	var approval context.Context
	if source == dialSignedRecord || source == dialApprovedSeed {
		if len(receipts) != 1 || receipts[0] == nil {
			return nil, ErrNoIntroduction
		}
		var original peer.AddrInfo
		var verified dialProvenance
		var until time.Time
		var err error
		if source == dialSignedRecord {
			// A curator receipt cannot be relabelled as a subject signature.
			if receipts[0].SeedContext() != nil {
				return nil, ErrNoIntroduction
			}
			original, verified, until, err = recordIntroduction(wire, g.sourceNow())
		} else {
			if len(wire) != 0 {
				return nil, ErrNoIntroduction
			}
			var route addressbook.SeedRoute
			route, err = receipts[0].SeedAuthority(g.sourceNow())
			if err == nil {
				original, err = seedIntroduction(route)
				verified = seedProvenance(route)
				until, approval = time.Unix(route.ExpiresAt, 0), receipts[0].SeedContext()
			}
		}
		if err != nil {
			return nil, err
		}
		if original.ID != info.ID {
			return nil, ErrNoIntroduction
		}
		if !receipts[0].Matches(verified.PublicKey, verified.RecordID) {
			return nil, ErrNoIntroduction
		}
		permitted := make(map[string]bool, len(original.Addrs))
		for _, addr := range original.Addrs {
			permitted[addr.String()] = true
		}
		for _, addr := range info.Addrs {
			if addr == nil || !permitted[addr.String()] {
				return nil, ErrNoIntroduction
			}
		}
		proof, expires = verified, until
	} else if (source != dialExplicit && source != dialLANDiscovery) || len(wire) != 0 || len(receipts) != 0 {
		return nil, ErrNoIntroduction
	}
	addresses := make(map[string]struct{}, len(info.Addrs))
	for _, addr := range info.Addrs {
		if addr == nil || len(addr.String()) > maxAddressLength {
			return nil, errLANOnly
		}
		if !g.permits(addr) && source != dialSignedRecord && source != dialApprovedSeed {
			return nil, errLANOnly
		}
		if !g.introducedRoute(proof, addr) {
			if g.permits(addr) {
				return nil, ErrDialPolicy
			}
			return nil, errLANOnly
		}
		addresses[addr.String()] = struct{}{}
	}
	owned, cancelOwned := context.WithCancel(ctx)
	stopApproval := func() bool { return true }
	if approval != nil {
		if approval.Err() != nil {
			cancelOwned()
			return nil, ErrNoIntroduction
		}
		stopApproval = context.AfterFunc(approval, cancelOwned)
	}
	cancel := func() { stopApproval(); cancelOwned() }
	lease := &dialAuthorization{ctx: owned, cancel: cancel, addresses: addresses, proof: proof, expires: expires, approval: approval}
	if len(receipts) == 1 {
		lease.receipt = receipts[0]
	}
	g.mu.Lock()
	if g.authorizations == nil {
		g.authorizations = make(map[peer.ID]*dialAuthorization)
	}
	if g.authorizations[info.ID] != nil || len(g.authorizations) >= maxRequests {
		g.mu.Unlock()
		cancel()
		return nil, ErrBusy
	}
	if (source == dialSignedRecord || source == dialApprovedSeed) && !receipts[0].Consume(proof.PublicKey, proof.RecordID) {
		g.mu.Unlock()
		cancel()
		return nil, ErrNoIntroduction
	}
	g.authorizations[info.ID] = lease
	g.mu.Unlock()
	return func() {
		cancel()
		g.mu.Lock()
		defer g.mu.Unlock()
		if g.authorizations[info.ID] == lease {
			delete(g.authorizations, info.ID)
		}
	}, nil
}

func (g *lanGater) authorization(id peer.ID, addr ma.Multiaddr) (*dialAuthorization, error) {
	g.mu.Lock()
	lease := g.authorizations[id]
	g.mu.Unlock()
	if lease != nil && !g.introducedRoute(lease.proof, addr) {
		return nil, ErrDialPolicy
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.authorizations[id] != lease {
		lease = nil
	}
	if lease != nil && lease.ctx.Err() == nil && (lease.approval == nil || lease.approval.Err() == nil) && (lease.expires.IsZero() || g.sourceNow().Before(lease.expires)) {
		if _, ok := lease.addresses[addr.String()]; ok {
			return lease, nil
		}
	}
	g.sourceCounts.UnintroducedRefused++
	return nil, ErrNoIntroduction
}

// DialSnapshot reports only the current transport invocation's counters. Reading
// it neither opens the book nor performs a connection attempt.
func (s *Service) DialSnapshot() policy.Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	snapshot := policy.Snapshot{Limits: policy.LAN()}
	if s.scope == nil || s.scope.ctx.Err() != nil {
		return snapshot
	}
	snapshot.Available = true
	if s.scope.gater.connectionCapacity() == policy.LighthouseConnections {
		snapshot.Limits = policy.Lighthouse()
	}
	peers := s.peersLocked(time.Now())
	snapshot.ConnectedPeers = len(peers)
	for _, peer := range peers {
		for _, family := range peer.Families {
			if family == "beacon" {
				snapshot.LANPeers++
			}
			if family == "internet" {
				snapshot.InternetPeers++
			}
		}
	}
	if s.scope.exchange != nil {
		records := s.scope.exchange.snapshot()
		snapshot.Records = &records
	}
	s.scope.gater.mu.Lock()
	snapshot.Counts = s.scope.gater.sourceCounts
	s.scope.gater.mu.Unlock()
	if observer := s.scope.observation; observer != nil && observer.dialer != nil {
		observer.dialer.g.mu.Lock()
		callbacks := observer.dialer.g.sourceCounts
		observer.dialer.g.mu.Unlock()
		snapshot.Counts.ApprovedSeed += callbacks.ApprovedSeed
		snapshot.Counts.SignedRecord += callbacks.SignedRecord
		snapshot.Counts.LANDiscovery += callbacks.LANDiscovery
		snapshot.Counts.Explicit += callbacks.Explicit
		snapshot.Counts.UnintroducedRefused += callbacks.UnintroducedRefused
	}
	return snapshot
}
