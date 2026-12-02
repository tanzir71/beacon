package policy

import (
	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
)

// CircuitEndpoint accepts a single numeric relay hop without the destination's
// terminal /p2p component. It grants no relay trust, socket or dial authority.
func CircuitEndpoint(address ma.Multiaddr) (ma.Multiaddr, peer.ID, bool) {
	if address == nil {
		return nil, "", false
	}
	parts := ma.Split(address)
	if len(parts) != 4 && len(parts) != 5 {
		return nil, "", false
	}
	last := len(parts) - 2
	if parts[last].Protocol().Code != ma.P_P2P || parts[last+1].Protocol().Code != ma.P_CIRCUIT {
		return nil, "", false
	}
	id, err := peer.Decode(parts[last].Value())
	if err != nil || id.String() != parts[last].Value() {
		return nil, "", false
	}
	direct := ma.Join(&parts[0], &parts[1])
	if last == 3 {
		direct = ma.Join(direct, &parts[2])
	}
	if _, _, valid := DirectEndpoint(direct); !valid {
		return nil, "", false
	}
	return direct, id, true
}
