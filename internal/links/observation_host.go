package links

import (
	"crypto/rand"
	"errors"
	"io"
	"sync"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peerstore"
	"github.com/libp2p/go-libp2p/core/sec"
	"github.com/libp2p/go-libp2p/core/transport"
	blankhost "github.com/libp2p/go-libp2p/p2p/host/blank"
	"github.com/libp2p/go-libp2p/p2p/host/eventbus"
	"github.com/libp2p/go-libp2p/p2p/muxer/yamux"
	"github.com/libp2p/go-libp2p/p2p/net/swarm"
	"github.com/libp2p/go-libp2p/p2p/net/upgrader"
	"github.com/libp2p/go-libp2p/p2p/security/noise"
	"github.com/libp2p/go-libp2p/p2p/transport/quicreuse"
	"github.com/quic-go/quic-go"
)

// AutoNAT needs a fresh authenticated dial and its one standard callback
// protocol. A full BasicHost also starts Identify and address/protocol updates
// on that short-lived connection, competing with the callback's shared bytes.
// Use the SDK's minimal host with the same guarded native transports instead.
func newObservationCallbackHost(s *Service, r *serviceScope, g *lanGater, peers peerstore.Peerstore) (host.Host, error) {
	key, id := s.opts.Identity.Libp2pPrivateKey(), s.opts.Identity.PeerID()
	if err := peers.AddPrivKey(id, key); err != nil {
		return nil, err
	}
	if err := peers.AddPubKey(id, key.GetPublic()); err != nil {
		return nil, err
	}
	rm := borrowedResourceManager{r.h.Network().ResourceManager()}
	muxers := []upgrader.StreamMuxer{{ID: yamux.ID, Muxer: yamux.DefaultTransport}}
	security, err := noise.New(noise.ID, key, muxers)
	if err != nil {
		return nil, err
	}
	u, err := upgrader.New([]sec.SecureTransport{security}, muxers, nil, rm, g)
	if err != nil {
		return nil, err
	}
	var reset quic.StatelessResetKey
	var token quic.TokenGeneratorKey
	if _, err := rand.Read(reset[:]); err != nil {
		return nil, err
	}
	if _, err := rand.Read(token[:]); err != nil {
		return nil, err
	}
	reuse, err := quicreuse.NewConnManager(reset, token, quicreuse.OverrideListenUDP(g.listenQUICUDP))
	if err != nil {
		return nil, err
	}
	n, err := swarm.NewSwarm(id, peers, eventbus.NewBus(), swarm.WithConnectionGater(g),
		swarm.WithMultiaddrResolver(g), swarm.WithResourceManager(rm),
		swarm.WithDialTimeout(connectionDialTimeout), swarm.WithDialRanker(g.rankAddresses))
	if err != nil {
		_ = reuse.Close()
		return nil, err
	}
	complete := false
	defer func() {
		if !complete {
			_ = n.Close()
			_ = reuse.Close()
		}
	}()
	constructors := []func() (transport.Transport, error){
		func() (transport.Transport, error) { return g.tcpTransport(u, rm, nil) },
		func() (transport.Transport, error) { return g.quicTransport(key, reuse, nil, g, rm) },
	}
	for _, construct := range constructors {
		t, err := construct()
		if err != nil {
			return nil, err
		}
		if err := n.AddTransport(t); err != nil {
			if closer, ok := t.(io.Closer); ok {
				_ = closer.Close()
			}
			return nil, err
		}
	}
	h := blankhost.NewBlankHost(n)
	if h == nil {
		return nil, ErrNoIntroduction
	}
	complete = true
	return &observationCallbackHost{Host: h, reuse: reuse}, nil
}

type observationCallbackHost struct {
	host.Host
	reuse *quicreuse.ConnManager
	once  sync.Once
	err   error
}

func (h *observationCallbackHost) Close() error {
	h.once.Do(func() { h.err = errors.Join(h.Host.Close(), h.reuse.Close()) })
	return h.err
}
