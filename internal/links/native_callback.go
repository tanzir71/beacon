package links

import (
	"net/netip"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
)

func (g *lanGater) callbackModeAllowed(callback *observationCallback, local ...netip.Addr) bool {
	if callback == nil || callback.ctx.Err() != nil {
		return false
	}
	if g.ordinaryWANAllowed() {
		return true
	}
	if !(g.ordinaryLANAllowed() || g.mailboxAllowed()) || !callback.localIP.IsValid() {
		return false
	}
	proof, known := g.nativeBeaconProof(callback.public, callback.address, time.Now())
	return known && proof.localIP == callback.localIP && (len(local) == 0 || len(local) == 1 && local[0] == callback.localIP)
}

func (g *lanGater) callbackSourceIsBeacon(source *peerSocketSource) bool {
	native, callback := source.native.Load(), source.callback
	if native == nil || callback == nil || callback.ctx.Err() != nil || native.id != callback.id || native.public != callback.public {
		return false
	}
	remote, _, valid := policy.DirectEndpoint(native.address)
	local, _, localValid := policy.DirectEndpoint(native.conn.LocalMultiaddr())
	proof, known := g.nativeBeaconProof(callback.public, callback.address, time.Now())
	return valid && localValid && known && remote.Addr() == callback.ip && local.Addr() == callback.localIP && local.Addr() == proof.localIP
}

func (o *observationScope) observationAllowed(observed *identifiedObservation) bool {
	if observed == nil || observed.source.ctx.Err() != nil || observed.conn.IsClosed() {
		return false
	}
	g := o.r.gater
	return g.ordinaryWANAllowed() || (g.ordinaryLANAllowed() || g.mailboxAllowed()) && g.connectionFamily(observed.conn.RemotePeer(), observed.conn.RemoteMultiaddr(), observed.conn.LocalMultiaddr()) == "beacon"
}
