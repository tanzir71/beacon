package links

import (
	ma "github.com/multiformats/go-multiaddr"
)

// This route permission belongs only to an actual accepted SDK-secured socket
// under this Run's explicit public role. Private protocols keep their own gates.
// The SDK relay access controller supplies no local endpoint; no geographic or
// private-family inference may use this lookup.
func (g *lanGater) publicControlRoute(address ma.Multiaddr) bool {
	if !g.publicWANAllowed() {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	match := func(source *peerSocketSource) bool {
		if source == nil || !source.publicControl || source.ctx.Err() != nil {
			return false
		}
		native := source.native.Load()
		return native != nil && !native.conn.IsClosed() && native.address.Equal(address) && g.nativeTransportAllowed(source)
	}
	for _, accepted := range g.acceptedTCP {
		if match(accepted.source.Load()) {
			return true
		}
	}
	for _, accepted := range g.incomingQUIC {
		if match(&accepted.source) {
			return true
		}
	}
	return false
}
