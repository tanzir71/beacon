package links

import (
	"context"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"
	msmux "github.com/multiformats/go-multistream"
)

func (r *serviceScope) openPeerStream(ctx context.Context, id peer.ID, family string) (network.Stream, error) {
	return r.openPeerProtocol(ctx, id, family, deliveryProtocol)
}

func (r *serviceScope) openPeerProtocol(ctx context.Context, id peer.ID, family string, selectedProtocol protocol.ID) (network.Stream, error) {
	if family == "" {
		return r.h.NewStream(network.WithNoDial(network.WithAllowLimitedConn(ctx, "introduced relay circuit"), "message requires a current introduced connection"), id, selectedProtocol)
	}
	connections := r.h.Network().ConnsToPeer(id)
	for _, limited := range []bool{false, true} {
		for _, conn := range connections {
			current := r.gater.connectionFamily(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr())
			if selectedProtocol == httpProtocol && !r.gater.privateConnectionAllowed(id, conn.RemoteMultiaddr(), conn.LocalMultiaddr()) {
				continue
			}
			if conn.Stat().Limited != limited || current != family || conn.IsClosed() || !r.gater.permitsRoute(conn.RemoteMultiaddr(), conn.LocalMultiaddr()) {
				continue
			}
			operation := ctx
			if limited {
				operation = network.WithAllowLimitedConn(ctx, "selected introduced circuit")
			}
			stream, err := conn.NewStream(operation)
			if err != nil {
				continue
			}
			stop := watchStream(ctx, stream)
			selected, err := msmux.SelectOneOf([]protocol.ID{selectedProtocol}, stream)
			stop()
			if err == nil {
				err = stream.SetProtocol(selected)
			}
			if err != nil {
				_ = stream.ResetWithError(network.StreamProtocolNegotiationFailed)
				continue
			}
			return stream, nil
		}
	}
	return nil, ErrPeerUnavailable
}

func peerConnected(n network.Network, id peer.ID) bool {
	state := n.Connectedness(id)
	return state == network.Connected || state == network.Limited
}
