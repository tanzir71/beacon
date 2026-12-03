package links

import (
	"context"
	"encoding/binary"
	"io"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"
	"github.com/tanzir71/beacon/internal/i18n"
)

const hostedProtocol protocol.ID = "/beacon/hosted-events/1.0.0"
const maxHostedFrame = 40 << 10

// ExchangeHostedVia uses only a current, admitted private connection in this
// family. Neither a phone claim nor a packet can add an address, dial a host,
// acquire a connection, enable a lighthouse role or bypass cautious mode.
func (s *Service) ExchangeHostedVia(ctx context.Context, family, securedHost string, payload []byte) ([]byte, error) {
	if family != "beacon" && family != "internet" {
		return nil, ErrPeerUnavailable
	}
	if len(payload) == 0 || len(payload) > maxHostedFrame {
		return nil, ErrTooLarge
	}
	s.mu.Lock()
	r := s.scope
	if r == nil || r.ctx.Err() != nil {
		s.mu.Unlock()
		return nil, ErrNotRunning
	}
	if !r.admit() {
		s.mu.Unlock()
		return nil, ErrBusy
	}
	s.mu.Unlock()
	defer r.release()
	r.mu.Lock()
	known, ok := r.peers[securedHost]
	r.mu.Unlock()
	if !ok {
		return nil, ErrPeerUnavailable
	}
	id, err := peer.Decode(known.PeerID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	stopRun := context.AfterFunc(r.ctx, cancel)
	defer stopRun()
	stream, err := r.openPeerProtocol(ctx, id, family, hostedProtocol)
	if err != nil {
		return nil, i18n.Join(ErrPeerUnavailable, ctx.Err(), err)
	}
	defer func() { _ = stream.Close() }()
	ctx, cancelPrivate := r.gater.privateOperation(ctx, stream.Conn())
	defer cancelPrivate()
	stop := watchStream(ctx, stream)
	defer stop()
	key, err := transportNostrKey(stream.Conn().RemotePublicKey())
	if err != nil || key != securedHost || stream.Conn().RemotePeer() != id || !r.gater.privateConnectionAllowed(id, stream.Conn().RemoteMultiaddr(), stream.Conn().LocalMultiaddr()) {
		_ = stream.Reset()
		return nil, ErrPeerUnavailable
	}
	if err := writeFrame(stream, 1, payload); err != nil {
		return nil, err
	}
	kind, reply, release, err := readHostedFrame(stream)
	if err != nil {
		return nil, err
	}
	defer release()
	if kind == 2 {
		return nil, ErrRejected
	}
	if ctx.Err() != nil || !r.gater.privateConnectionAllowed(id, stream.Conn().RemoteMultiaddr(), stream.Conn().LocalMultiaddr()) {
		return nil, ErrPeerUnavailable
	}
	if _, err := r.remember(stream.Conn()); err != nil {
		return nil, err
	}
	return reply, nil
}

func readHostedFrame(stream network.Stream) (byte, []byte, func(), error) {
	var header [5]byte
	if _, err := io.ReadFull(stream, header[:]); err != nil {
		return 0, nil, nil, err
	}
	n := binary.BigEndian.Uint32(header[1:])
	if n > maxHostedFrame || header[0] > 2 || header[0] != 1 && n != 0 || header[0] == 1 && n == 0 {
		return 0, nil, nil, ErrRejected
	}
	length := int(n) // #nosec G115 -- bounded to 40 KiB above on every platform.
	if err := stream.Scope().ReserveMemory(length, network.ReservationPriorityAlways); err != nil {
		return 0, nil, nil, err
	}
	release := func() { stream.Scope().ReleaseMemory(length) }
	payload := make([]byte, length)
	if _, err := io.ReadFull(stream, payload); err != nil {
		release()
		return 0, nil, nil, err
	}
	return header[0], payload, release, nil
}

func (s *Service) prepareHosted(r *serviceScope) {
	if s.opts.ReceiveHosted == nil {
		return
	}
	r.h.SetStreamHandler(hostedProtocol, func(stream network.Stream) {
		if !r.gater.privateReceptionAllowed(stream.Conn().RemotePeer(), stream.Conn().RemoteMultiaddr(), stream.Conn().LocalMultiaddr()) || !r.admit() {
			_ = stream.Reset()
			return
		}
		defer r.release()
		defer func() { _ = stream.Close() }()
		ctx, cancel := context.WithTimeout(r.ctx, requestTimeout)
		defer cancel()
		ctx, cancelPrivate := r.gater.privateOperation(ctx, stream.Conn())
		defer cancelPrivate()
		stop := watchStream(ctx, stream)
		defer stop()
		host, err := r.remember(stream.Conn())
		if err != nil {
			_ = stream.Reset()
			return
		}
		kind, payload, release, err := readHostedFrame(stream)
		if err != nil {
			_ = stream.Reset()
			return
		}
		defer release()
		if kind != 1 {
			_ = stream.Reset()
			return
		}
		reply, err := s.callHosted(ctx, r.gater.connectionFamily(stream.Conn().RemotePeer(), stream.Conn().RemoteMultiaddr(), stream.Conn().LocalMultiaddr()), host, payload)
		if err != nil || ctx.Err() != nil || len(reply) > maxHostedFrame || !r.gater.privateReceptionAllowed(stream.Conn().RemotePeer(), stream.Conn().RemoteMultiaddr(), stream.Conn().LocalMultiaddr()) {
			_ = writeFrame(stream, 2, nil)
			return
		}
		kind = 1
		if len(reply) == 0 {
			kind = 0
		}
		if writeFrame(stream, kind, reply) != nil {
			_ = stream.Reset()
		}
	})
}

func (s *Service) callHosted(ctx context.Context, family, host string, payload []byte) (reply []byte, err error) {
	defer func() {
		if recover() != nil {
			reply = nil
			err = ErrRejected
		}
	}()
	return s.opts.ReceiveHosted(ctx, family, host, payload)
}
