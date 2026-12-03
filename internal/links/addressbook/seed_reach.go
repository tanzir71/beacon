package addressbook

import (
	"context"
	"net/netip"
	"slices"
	"time"

	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/policy"
)

// MaxSeedReachFrom bounds curator-signed audience prefixes. These describe
// where a relative topology assertion applies, never permission to dial a range.
const MaxSeedReachFrom = 8

func validSeedReach(m SeedManifest) bool {
	if m.Version != 3 {
		if len(m.ReachFrom) != 0 {
			return false
		}
		for _, entry := range m.Entries {
			if entry.ReachScope != "" {
				return false
			}
		}
		return true
	}
	if len(m.ReachFrom) == 0 || len(m.ReachFrom) > MaxSeedReachFrom {
		return false
	}
	for i, raw := range m.ReachFrom {
		prefix, err := netip.ParsePrefix(raw)
		if err != nil || prefix.String() != raw || prefix != prefix.Masked() || prefix.Bits() == 0 || prefix.Addr().Is4In6() || !prefix.Addr().IsGlobalUnicast() || i > 0 && raw <= m.ReachFrom[i-1] {
			return false
		}
	}
	var scoped, observer bool
	for _, entry := range m.Entries {
		switch entry.ReachScope {
		case "":
		case "own_network", "domestic", "abroad":
			scoped = true
		default:
			return false
		}
		observer = observer || slices.Contains(entry.Roles, "observation")
	}
	return scoped && observer
}

// SeedReachAuthority is immutable verified metadata from one currently approved
// list. It grants no dial authority. Only the book can construct a usable value;
// exported SeedRoute fields cannot manufacture or widen its signed claims.
type SeedReachAuthority struct {
	key, digest string
	epoch       *seedEpoch
	issuedAt    int64
	expires     time.Time
	from        []netip.Prefix
	entries     map[string]SeedEntry
}

func newSeedReachAuthority(review SeedReview, epoch *seedEpoch) *SeedReachAuthority {
	if !review.Valid || len(review.ReachFrom) == 0 {
		return nil
	}
	a := &SeedReachAuthority{key: review.Key, digest: review.Digest, epoch: epoch, issuedAt: review.IssuedAt, expires: time.Unix(review.ExpiresAt, 0), entries: make(map[string]SeedEntry, len(review.Entries))}
	for _, raw := range review.ReachFrom {
		a.from = append(a.from, netip.MustParsePrefix(raw)) // Already strictly verified.
	}
	for _, entry := range review.Entries {
		a.entries[entry.PublicKey] = cloneSeedEntry(entry)
	}
	return a
}

// ReachAuthority returns sealed metadata only for an unchanged book-issued route.
// Reading this and classifying below perform no store, DNS or network I/O.
func (r SeedRoute) ReachAuthority(now time.Time) *SeedReachAuthority {
	a := r.reach
	if !a.current(now) || r.epoch != a.epoch || r.ListKey != a.key || r.Digest != a.digest || r.ExpiresAt != a.expires.Unix() {
		return nil
	}
	e, ok := a.entries[r.Entry.PublicKey]
	if !ok || e.PeerID != r.Entry.PeerID || e.NetworkBucket != r.Entry.NetworkBucket || e.ReachScope != r.Entry.ReachScope || !slices.Equal(e.Addresses, r.Entry.Addresses) || !slices.Equal(e.Roles, r.Entry.Roles) {
		return nil
	}
	return a
}

func (a *SeedReachAuthority) current(now time.Time) bool {
	return a != nil && a.epoch != nil && a.epoch.ctx.Err() == nil && !seedInFuture(a.issuedAt, now) && now.Before(a.expires)
}

// Context exposes only the live approval epoch of this sealed metadata. It
// grants no socket permission; callers must still bind exact targets, current
// observation, policy, source admission and all connection/traffic limits.
func (a *SeedReachAuthority) Context(now time.Time) context.Context {
	if !a.current(now) {
		return nil
	}
	return a.epoch.ctx
}

// ObservationBootstrap permits only a bounded observation phase for the exact
// original approved list/entry. Without an observed audience it conveys no
// domestic scope or application permission. A socket still needs its receipt.
func (a *SeedReachAuthority) ObservationBootstrap(listKey, digest, public string, address ma.Multiaddr, now time.Time) (context.Context, time.Time) {
	if !a.current(now) || a.key != listKey || a.digest != digest {
		return nil, time.Time{}
	}
	entry, exact := a.introduced(public, address)
	if !exact || !slices.Contains(entry.Roles, "observation") || entry.ReachScope != "domestic" && entry.ReachScope != "own_network" {
		return nil, time.Time{}
	}
	return a.epoch.ctx, a.expires
}

func (a *SeedReachAuthority) introduced(public string, address ma.Multiaddr) (SeedEntry, bool) {
	entry, ok := a.entries[public]
	if _, _, direct := policy.DirectEndpoint(address); !ok || !direct {
		return SeedEntry{}, false
	}
	return entry, slices.Contains(entry.Addresses, address.String()+"/p2p/"+entry.PeerID)
}

// Classify binds a curator's relative scope to both actual secured endpoints
// and an address reported by an introduced observation lighthouse in THIS list.
// A subject's own bucket, another observer or a migrated endpoint is insufficient.
// Callers must establish live authenticated answers and observer freshness first.
func (a *SeedReachAuthority) Classify(target string, address ma.Multiaddr, observer string, observerAddress ma.Multiaddr, observedIP netip.Addr, now time.Time) (string, time.Time) {
	if !a.current(now) || !observedIP.IsValid() {
		return "", time.Time{}
	}
	entry, ok := a.introduced(target, address)
	if !ok || entry.ReachScope == "" {
		return "", time.Time{}
	}
	return a.classifyEntry(entry, observer, observerAddress, observedIP, now)
}

// ClassifyPeerIP handles an incoming peer's ephemeral source port. Callers must
// independently verify its secured peer ID, current subject-signed IP and session
// consent. This metadata cannot authorize a new destination or listener port.
func (a *SeedReachAuthority) ClassifyPeerIP(target, peerID string, targetIP netip.Addr, observer string, observerAddress ma.Multiaddr, observedIP netip.Addr, now time.Time) (string, time.Time) {
	if !a.current(now) || !targetIP.IsValid() || !observedIP.IsValid() {
		return "", time.Time{}
	}
	entry, ok := a.entries[target]
	if !ok || entry.PeerID != peerID || entry.ReachScope == "" {
		return "", time.Time{}
	}
	for _, raw := range entry.Addresses {
		address, err := ma.NewMultiaddr(raw)
		if err != nil {
			continue
		}
		direct, _ := ma.SplitLast(address)
		endpoint, _, valid := policy.DirectEndpoint(direct)
		if valid && endpoint.Addr() == targetIP {
			return a.classifyEntry(entry, observer, observerAddress, observedIP, now)
		}
	}
	return "", time.Time{}
}

// ClassifyCircuit binds the destination's exact introduced identity and circuit
// route. Neither a LAN first hop nor that relay's own scope classifies the peer.
// The caller must independently admit both the relay and destination sources.
func (a *SeedReachAuthority) ClassifyCircuit(target, peerID string, address ma.Multiaddr, observer string, observerAddress ma.Multiaddr, observedIP netip.Addr, now time.Time) (string, time.Time) {
	if !a.current(now) {
		return "", time.Time{}
	}
	if _, _, valid := policy.CircuitEndpoint(address); !valid {
		return "", time.Time{}
	}
	entry, ok := a.entries[target]
	if !ok || entry.PeerID != peerID || entry.ReachScope == "" || !slices.Contains(entry.Addresses, address.String()+"/p2p/"+entry.PeerID) {
		return "", time.Time{}
	}
	return a.classifyEntry(entry, observer, observerAddress, observedIP, now)
}

func (a *SeedReachAuthority) classifyEntry(entry SeedEntry, observer string, observerAddress ma.Multiaddr, observedIP netip.Addr, now time.Time) (string, time.Time) {
	if a.AcceptsObservation(observer, observerAddress, observedIP, now) {
		return entry.ReachScope, a.expires
	}
	return "", time.Time{}
}

// AcceptsObservation binds an SDK Identify result to a current explicitly
// approved observer/audience, including provider-internal addresses. It alone
// grants neither target scope, listener reachability nor application permission.
func (a *SeedReachAuthority) AcceptsObservation(observer string, observerAddress ma.Multiaddr, observedIP netip.Addr, now time.Time) bool {
	if !a.current(now) || !observedIP.IsValid() {
		return false
	}
	observing, ok := a.introduced(observer, observerAddress)
	if !ok || !slices.Contains(observing.Roles, "observation") {
		return false
	}
	for _, prefix := range a.from {
		if prefix.Contains(observedIP) {
			return true
		}
	}
	return false
}
