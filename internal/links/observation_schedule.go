package links

import (
	"errors"
	"slices"
	"strings"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/p2p/protocol/autonatv2"
	ma "github.com/multiformats/go-multiaddr"
)

// Native listener enumeration has no preference order. Keep the best four
// candidates independently of enumeration order, with QUIC before TCP.
func addObservationCandidate(current []ma.Multiaddr, address ma.Multiaddr) []ma.Multiaddr {
	if slices.ContainsFunc(current, func(existing ma.Multiaddr) bool { return existing.Equal(address) }) {
		return current
	}
	current = append(current, address)
	slices.SortFunc(current, func(a, b ma.Multiaddr) int {
		_, aErr := a.ValueForProtocol(ma.P_QUIC_V1)
		_, bErr := b.ValueForProtocol(ma.P_QUIC_V1)
		if (aErr == nil) != (bErr == nil) {
			if aErr == nil {
				return -1
			}
			return 1
		}
		return strings.Compare(a.String(), b.String())
	})
	if len(current) > maxPublicAddresses {
		if _, err := current[maxPublicAddresses-1].ValueForProtocol(ma.P_QUIC_V1); err == nil {
			for _, fallback := range current[maxPublicAddresses:] {
				if _, err := fallback.ValueForProtocol(ma.P_TCP); err == nil {
					current[maxPublicAddresses-1] = fallback
					break
				}
			}
		}
		current = current[:maxPublicAddresses]
	}
	return current
}

// The SDK checks one selected candidate per call and throttles each server for
// two minutes. Retain fallback progress between those calls, without making an
// extra probe or bypassing that throttle. All state belongs to this native Run.
type observationPlan struct {
	connection string
	addresses  []string
	position   int
}

func (p *observationPlan) requests(connection string, addresses []ma.Multiaddr) []autonatv2.Request {
	current := make([]string, len(addresses))
	for index, address := range addresses {
		current[index] = address.String()
	}
	if connection != p.connection || !slices.Equal(current, p.addresses) {
		p.connection, p.addresses, p.position = connection, current, 0
	}
	requests := make([]autonatv2.Request, len(addresses))
	for index := range addresses {
		requests[index].Addr = addresses[(p.position+index)%len(addresses)]
	}
	return requests
}

func (p *observationPlan) complete(result autonatv2.Result, err error) {
	if len(p.addresses) == 0 || errors.Is(err, autonatv2.ErrNoPeers) {
		return
	}
	if result.Addr != nil {
		if index := slices.Index(p.addresses, result.Addr.String()); index >= 0 {
			p.position = index
		}
	}
	if err == nil && result.Reachability == network.ReachabilityPublic {
		return // Retain the actually verified address until this source/set changes.
	}
	if err != nil || result.AllAddrsRefused || result.Reachability == network.ReachabilityPrivate {
		p.position = (p.position + 1) % len(p.addresses)
	}
}
