package links

import (
	"context"
	"sync"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/peerstore"
	"github.com/libp2p/go-libp2p/core/protocol"
	"github.com/libp2p/go-libp2p/p2p/protocol/holepunch"
	ma "github.com/multiformats/go-multiaddr"
	msmux "github.com/multiformats/go-multistream"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/policy"
)

type holePunchHost struct {
	host.Host
	owner *holePunchScope
}

func (h *holePunchHost) Peerstore() peerstore.Peerstore {
	return holePunchPeerstore{Peerstore: h.Host.Peerstore()}
}

type holePunchPeerstore struct{ peerstore.Peerstore }

// Normal routing has already tried direct routes. The SDK must coordinate its
// simultaneous attempt rather than redialing Identify's untrusted peerstore.
func (holePunchPeerstore) Addrs(peer.ID) []ma.Multiaddr { return nil }

func (h *holePunchHost) Network() network.Network {
	return &holePunchNetwork{Network: h.Host.Network(), owner: h.owner}
}

type holePunchNetwork struct {
	network.Network
	owner *holePunchScope
}

// Links' bounded owner dispatches standard DirectConnect after the current
// durable retry permits it. SDK per-connection notification goroutines would
// otherwise start immediately, outside that scheduler.
func (n *holePunchNetwork) Notify(network.Notifiee)     { n.owner.ready.Store(true) }
func (n *holePunchNetwork) StopNotify(network.Notifiee) { n.owner.ready.Store(false) }

func (h *holePunchHost) NewStream(ctx context.Context, id peer.ID, ids ...protocol.ID) (network.Stream, error) {
	attempt := h.owner.current(id)
	if attempt == nil || attempt.dialed.Load() || len(ids) != 1 || ids[0] != holepunch.Protocol {
		return nil, ErrNoIntroduction
	}
	op, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(attempt.ctx, cancel)
	defer func() { stop(); cancel() }()
	stream, err := attempt.conn.NewStream(network.WithNoDial(network.WithAllowLimitedConn(op, "signed direct upgrade"), "existing circuit coordination"))
	if err != nil {
		return nil, err
	}
	watch := watchStream(op, stream)
	_, err = msmux.SelectOneOf(ids, stream)
	watch()
	if err == nil {
		err = stream.SetProtocol(holepunch.Protocol)
	}
	if err != nil {
		_ = stream.Reset()
		return nil, err
	}
	return h.owner.wrap(stream, attempt)
}

func (h *holePunchHost) SetStreamHandler(id protocol.ID, handler network.StreamHandler) {
	if id != holepunch.Protocol {
		return
	}
	h.Host.SetStreamHandler(id, func(stream network.Stream) {
		if !h.owner.r.admit() {
			_ = stream.Reset()
			return
		}
		defer h.owner.r.release()
		attempt, err := h.owner.begin(stream.Conn())
		if err != nil {
			_ = stream.Reset()
			return
		}
		defer attempt.finish()
		wrapped, err := h.owner.wrap(stream, attempt)
		if err != nil {
			return
		}
		defer func() { _ = wrapped.Reset() }()
		defer func() {
			if recover() != nil && h.owner.r.ctx.Err() == nil {
				select {
				case h.owner.r.failures <- i18n.Errorf("lighthouse.errorWorker"):
				default:
				}
			}
		}()
		handler(wrapped)
	})
}

func (h *holePunchHost) Connect(ctx context.Context, info peer.AddrInfo) error {
	attempt := h.owner.current(info.ID)
	simultaneous, _, _ := network.GetSimultaneousConnect(ctx)
	force, _ := network.GetForceDirectDial(ctx)
	if attempt == nil || !simultaneous || !force || len(info.Addrs) == 0 || len(info.Addrs) > maxAddresses || !attempt.dialed.CompareAndSwap(false, true) {
		return ErrNoIntroduction
	}
	addresses := intersectPunchAddresses(info.Addrs, attempt.info.Addrs)
	if len(addresses) != len(info.Addrs) {
		return ErrNoIntroduction
	}
	// The SDK's simultaneous-connect ranker schedules all candidates at once.
	// Retain at most the preferred QUIC and TCP candidate; native per-peer
	// serialization and the original two-connection cap still apply.
	ranked := h.owner.r.gater.rankAddresses(addresses)
	selected := peer.AddrInfo{ID: info.ID}
	protocols := make(map[int]bool, 2)
	for _, candidate := range ranked {
		_, protocol, valid := policy.DirectEndpoint(candidate.Addr)
		if valid && !protocols[protocol] && len(selected.Addrs) < 2 {
			selected.Addrs = append(selected.Addrs, candidate.Addr)
			protocols[protocol] = true
		}
	}
	if len(selected.Addrs) == 0 {
		return ErrNoIntroduction
	}
	g := h.owner.r.gater
	g.mu.Lock()
	lease := g.authorizations[info.ID]
	if lease == nil || lease.receipt != attempt.receipt || lease.ctx.Err() != nil {
		g.mu.Unlock()
		return ErrNoIntroduction
	}
	lease.addresses = make(map[string]struct{}, len(selected.Addrs))
	for _, address := range selected.Addrs {
		lease.addresses[address.String()] = struct{}{}
	}
	g.mu.Unlock()
	op, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(attempt.ctx, cancel)
	defer func() { stop(); cancel() }()
	arrived := make(chan struct{}, 1)
	notice := &network.NotifyBundle{ConnectedF: func(_ network.Network, conn network.Conn) {
		if conn.RemotePeer() == info.ID && !conn.Stat().Limited {
			select {
			case arrived <- struct{}{}:
			default:
			}
		}
	}}
	h.Host.Network().Notify(notice)
	defer h.Host.Network().StopNotify(notice)
	dialErr := h.Host.Connect(op, selected)
	// In simultaneous TCP, the listening socket can accept the shared four-tuple
	// before its outgoing connect completes. That connect may report EADDRINUSE
	// while the authenticated incoming connection is still finishing Noise.
	// Await that outcome within this same SDK operation, without a second dial.
	var direct network.Conn
	for direct == nil && op.Err() == nil && attempt.ctx.Err() == nil {
		for _, conn := range h.Host.Network().ConnsToPeer(info.ID) {
			if _, _, valid := policy.DirectEndpoint(conn.RemoteMultiaddr()); valid && !conn.IsClosed() && !conn.Stat().Limited && g.connectionAllowed(info.ID, conn.RemoteMultiaddr(), conn.LocalMultiaddr()) {
				direct = conn
				break
			}
		}
		if direct == nil {
			select {
			case <-arrived:
			case <-op.Done():
			}
		}
	}
	if direct == nil {
		if dialErr != nil {
			return dialErr
		}
		return ErrNoIntroduction
	}
	if err := h.owner.s.refreshPeerEvidence(op, h.owner.r, direct); err == nil {
		_ = h.owner.store.DialSucceeded(op, attempt.receipt)
	}
	return nil
}

type holePunchStream struct {
	network.Stream
	attempt *holePunchAttempt
	stop    func()
	once    sync.Once
	err     error
}

func (p *holePunchScope) wrap(stream network.Stream, attempt *holePunchAttempt) (*holePunchStream, error) {
	p.r.mu.Lock()
	if p.r.closing || attempt.ctx.Err() != nil {
		p.r.mu.Unlock()
		_ = stream.Reset()
		return nil, ErrNotRunning
	}
	p.r.wg.Add(1)
	p.r.mu.Unlock()
	wrapped := &holePunchStream{Stream: stream, attempt: attempt, stop: watchStream(attempt.ctx, stream)}
	p.mu.Lock()
	if p.closed || len(p.streams) >= policy.MaxStreams {
		p.mu.Unlock()
		wrapped.stop()
		p.r.wg.Done()
		_ = stream.Reset()
		return nil, ErrBusy
	}
	p.streams[wrapped] = struct{}{}
	p.mu.Unlock()
	return wrapped, nil
}

func (s *holePunchStream) finish(closeStream func() error) error {
	s.once.Do(func() {
		// Keep setup cancellation installed until native Close finishes. A
		// graceful close can itself wait on the shared socket byte allowance.
		s.err = closeStream()
		s.stop()
		s.attempt.owner.mu.Lock()
		delete(s.attempt.owner.streams, s)
		s.attempt.owner.mu.Unlock()
		s.attempt.owner.r.wg.Done()
	})
	return s.err
}

func (s *holePunchStream) Close() error { return s.finish(s.Stream.Close) }
func (s *holePunchStream) Reset() error { return s.finish(s.Stream.Reset) }
func (s *holePunchStream) ResetWithError(code network.StreamErrorCode) error {
	return s.finish(func() error { return s.Stream.ResetWithError(code) })
}
func (s *holePunchStream) allowed() bool {
	return s.attempt.ctx.Err() == nil && s.attempt.owner.allowed() && !s.Conn().IsClosed() && s.attempt.owner.r.gater.connectionAllowed(s.Conn().RemotePeer(), s.Conn().RemoteMultiaddr(), s.Conn().LocalMultiaddr())
}
func (s *holePunchStream) Read(data []byte) (int, error) {
	if !s.allowed() {
		_ = s.Reset()
		return 0, ErrNoIntroduction
	}
	return s.Stream.Read(data)
}
func (s *holePunchStream) Write(data []byte) (int, error) {
	if !s.allowed() {
		_ = s.Reset()
		return 0, ErrNoIntroduction
	}
	return s.Stream.Write(data)
}
