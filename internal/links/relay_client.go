package links

import (
	"context"
	"sync"
	"time"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"
	"github.com/libp2p/go-libp2p/core/transport"
	"github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/client"
	"github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/proto"
	ma "github.com/multiformats/go-multiaddr"
	msmux "github.com/multiformats/go-multistream"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
	"github.com/tanzir71/beacon/internal/links/policy"
)

type relaySourceStore interface {
	Record(context.Context, string, time.Time) ([]byte, error)
	AuthorizePeerRecordFor(context.Context, context.Context, []byte, time.Time) (context.Context, context.CancelFunc, error)
}

// A destination's circuit address never introduces its relay. Sources come only
// from an already authorized direct connection and that relay's current record.
type relaySource struct {
	owner           *relayClientScope
	conn            network.Conn
	ctx             context.Context
	cancel          context.CancelFunc
	address         ma.Multiaddr
	nextReservation time.Time
}

func (s *relaySource) allowed() bool {
	g := s.owner.r.gater
	widerUse := g.ordinaryWANAllowed() || g.mailboxAllowed() || g.relayBeaconPath(s)
	return widerUse && s.ctx.Err() == nil && !s.conn.IsClosed() && g.connectionAllowed(s.conn.RemotePeer(), s.conn.RemoteMultiaddr(), s.conn.LocalMultiaddr()) && g.permitsRoute(s.conn.RemoteMultiaddr(), s.conn.LocalMultiaddr())
}

func (s *relayClientScope) allowed() bool {
	return s.r.ctx.Err() == nil && (s.r.gater.ordinaryLANAllowed() || s.r.gater.anyWANAllowed())
}

type relayReservation struct {
	source  *relaySource
	ctx     context.Context
	cancel  context.CancelFunc
	stop    func() bool
	timer   *time.Timer
	expires time.Time
	renew   time.Time
}

type relayClientScope struct {
	r           *serviceScope
	store       relaySourceStore
	sdk         *client.Client
	host        *relayClientHost
	mu          sync.Mutex
	sources     map[string]*relaySource
	reservation *relayReservation
	streams     map[*relayClientStream]struct{}
	circuits    map[*circuitSession]struct{}
	closed      bool
}

func (s *Service) prepareRelayClient(r *serviceScope, upgrader transport.Upgrader) error {
	store, ok := s.opts.Records.(relaySourceStore)
	if !ok {
		return nil
	}
	owner := &relayClientScope{r: r, store: store, sources: make(map[string]*relaySource), streams: make(map[*relayClientStream]struct{}), circuits: make(map[*circuitSession]struct{})}
	owner.host = &relayClientHost{Host: r.h, owner: owner}
	sdk, err := client.New(owner.host, &circuitUpgrader{Upgrader: upgrader, owner: owner})
	if err != nil {
		return err
	}
	owner.sdk = sdk
	native := r.h.Network().(transport.TransportNetwork)
	if err := native.AddTransport(&circuitTransport{Transport: sdk, owner: owner}); err != nil {
		_ = sdk.Close()
		return err
	}
	r.relayClient = owner
	r.gater.relayClient.Store(owner)
	if err := native.Listen(ma.StringCast("/p2p-circuit")); err != nil {
		return err
	}
	sdk.Start()
	return nil
}

func (s *relayClientScope) source(address ma.Multiaddr, incoming bool) *relaySource {
	direct, id, valid := policy.CircuitEndpoint(address)
	if !valid {
		return nil
	}
	wanted, _, _ := policy.DirectEndpoint(direct)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, source := range s.sources {
		if source.conn.RemotePeer() != id || !source.allowed() {
			continue
		}
		if !incoming && source.address.Equal(direct) {
			return source
		}
		// A reciprocal native connection can use an ephemeral remote port. STOP
		// still needs our own reservation and the exact relay identity and IP.
		actual, _, _ := policy.DirectEndpoint(source.address)
		reservation := s.reservation
		if incoming && actual.Addr() == wanted.Addr() && reservation != nil && reservation.source == source && reservation.ctx.Err() == nil && time.Now().Before(reservation.expires) {
			return source
		}
	}
	return nil
}

func (s *relayClientScope) publicationCandidate() ma.Multiaddr {
	if !s.allowed() {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	reservation := s.reservation
	if reservation == nil || reservation.ctx.Err() != nil || !reservation.source.allowed() || !time.Now().Before(reservation.expires) {
		return nil
	}
	return reservation.source.address.Encapsulate(ma.StringCast("/p2p/" + reservation.source.conn.RemotePeer().String() + "/p2p-circuit"))
}

func (s *relayClientScope) snapshot() lighthouse.RelayClientSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := lighthouse.RelayClientSnapshot{Available: !s.closed && s.r.ctx.Err() == nil, Circuits: len(s.circuits)}
	reservation := s.reservation
	if s.allowed() && reservation != nil && reservation.ctx.Err() == nil && reservation.source.allowed() && time.Now().Before(reservation.expires) {
		result.Reserved, result.ExpiresAt = true, reservation.expires.Unix()
	}
	return result
}

func (s *relayClientScope) start() {
	s.r.wg.Add(1)
	go func() {
		defer s.r.wg.Done()
		defer func() {
			if recover() != nil && s.r.ctx.Err() == nil {
				select {
				case s.r.failures <- i18n.Errorf("lighthouse.errorWorker"):
				default:
				}
			}
		}()
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		next := make(map[string]time.Time)
		for {
			select {
			case <-s.r.ctx.Done():
				return
			case now := <-ticker.C:
				s.refresh(now, next)
			}
		}
	}()
}

func (s *relayClientScope) refresh(now time.Time, next map[string]time.Time) {
	connections := s.r.h.Network().Conns()
	live := make(map[string]bool, len(connections))
	for _, conn := range connections {
		live[conn.ID()] = !conn.IsClosed()
	}
	s.mu.Lock()
	for key, source := range s.sources {
		if !live[key] || !source.allowed() {
			source.cancel()
			delete(s.sources, key)
		}
	}
	for key := range next {
		if !live[key] {
			delete(next, key)
		}
	}
	reservation := s.reservation
	if reservation != nil && (reservation.ctx.Err() != nil || !reservation.source.allowed() || !now.Before(reservation.expires)) {
		reservation.stop()
		reservation.timer.Stop()
		reservation.cancel()
		s.reservation = nil
	}
	s.mu.Unlock()
	if !s.allowed() {
		s.retireCircuits()
		return
	}
	// Bounded single-row lookups, no directory scan or independent dials.
	checked := 0
	added := false
	for _, conn := range connections {
		if checked == 4 {
			break
		}
		if conn.IsClosed() || !s.r.gater.permitsRoute(conn.RemoteMultiaddr(), conn.LocalMultiaddr()) {
			continue
		}
		if _, _, valid := policy.DirectEndpoint(conn.RemoteMultiaddr()); !valid || now.Before(next[conn.ID()]) {
			continue
		}
		s.mu.Lock()
		known := s.sources[conn.ID()] != nil
		s.mu.Unlock()
		if known {
			continue
		}
		checked++
		next[conn.ID()] = now.Add(15 * time.Second)
		public, err := transportNostrKey(conn.RemotePublicKey())
		if err != nil {
			continue
		}
		op, cancelOp := context.WithTimeout(s.r.ctx, requestTimeout)
		lookupTime := time.Now()
		wire, err := s.store.Record(op, public, lookupTime)
		if err == nil {
			info, proof, _, verifyErr := recordIntroduction(wire, time.Now())
			var matched ma.Multiaddr
			actual, actualProtocol, direct := policy.DirectEndpoint(conn.RemoteMultiaddr())
			for _, address := range info.Addrs {
				if address.Equal(conn.RemoteMultiaddr()) {
					matched = address
					break
				}
				endpoint, protocol, valid := policy.DirectEndpoint(address)
				if conn.Stat().Direction == network.DirInbound && direct && valid && protocol == actualProtocol && endpoint.Addr() == actual.Addr() && s.r.gater.restrictedConnectionContext(info.ID, conn.RemoteMultiaddr()) != nil {
					matched = address
				}
			}
			if verifyErr == nil && proof.Relay && info.ID == conn.RemotePeer() && matched != nil && s.r.gater.connectionAllowed(info.ID, conn.RemoteMultiaddr(), conn.LocalMultiaddr()) {
				ctx, cancel, authErr := s.store.AuthorizePeerRecordFor(op, s.r.ctx, wire, time.Now())
				if authErr == nil {
					source := &relaySource{owner: s, conn: conn, ctx: ctx, cancel: cancel, address: matched}
					s.mu.Lock()
					if !s.closed && len(s.sources) < s.r.gater.connectionCapacity() && source.allowed() {
						s.sources[conn.ID()] = source
						added = true
					} else {
						cancel()
					}
					s.mu.Unlock()
				}
			}
		}
		cancelOp()
	}
	if added {
		s.r.wakeRecordRouting()
	}
	s.mu.Lock()
	reservation = s.reservation
	var chosen *relaySource
	if reservation != nil && now.Before(reservation.renew) {
		s.mu.Unlock()
		return
	}
	if reservation != nil {
		chosen = reservation.source
	} else {
		for _, source := range s.sources {
			if source.allowed() && !now.Before(source.nextReservation) && (chosen == nil || source.conn.ID() < chosen.conn.ID()) {
				chosen = source
			}
		}
	}
	if chosen == nil || now.Before(chosen.nextReservation) {
		s.mu.Unlock()
		return
	}
	chosen.nextReservation = now.Add(time.Minute)
	s.mu.Unlock()
	op, cancel := context.WithTimeout(s.r.ctx, requestTimeout)
	op = context.WithValue(op, relayHopKey{}, chosen)
	result, err := client.Reserve(op, s.host, peer.AddrInfo{ID: chosen.conn.RemotePeer()})
	cancel()
	if err != nil || result.Voucher == nil || result.Voucher.Relay != chosen.conn.RemotePeer() || result.Voucher.Peer != s.r.localID || !chosen.allowed() {
		return
	}
	expires := result.Expiration
	if maximum := time.Now().Add(time.Hour); maximum.Before(expires) {
		expires = maximum
	}
	if deadline, ok := chosen.ctx.Deadline(); ok && deadline.Before(expires) {
		expires = deadline
	}
	if !expires.After(time.Now()) {
		return
	}
	s.mu.Lock()
	if !s.closed && s.allowed() && chosen.allowed() {
		if s.reservation == nil || s.reservation.ctx.Err() != nil || s.reservation.source != chosen {
			if old := s.reservation; old != nil {
				old.stop()
				old.timer.Stop()
				old.cancel()
			}
			ctx, cancel := context.WithCancel(s.r.ctx)
			reservation = &relayReservation{source: chosen, ctx: ctx, cancel: cancel}
			reservation.stop = context.AfterFunc(chosen.ctx, cancel)
			reservation.timer = time.AfterFunc(time.Until(expires), cancel)
			s.reservation = reservation
		} else {
			reservation = s.reservation
			reservation.timer.Reset(time.Until(expires))
		}
		reservation.expires = expires
		reservation.renew = time.Now().Add(time.Until(expires) * 3 / 4)
	}
	s.mu.Unlock()
	if s.r.exchange != nil {
		s.r.exchange.signal()
	}
}

func (s *relayClientScope) retireCircuits() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reservation != nil {
		s.reservation.cancel()
	}
	for session := range s.circuits {
		session.cancel()
	}
}

func (s *relayClientScope) close() {
	s.mu.Lock()
	s.closed = true
	for _, source := range s.sources {
		source.cancel()
	}
	if s.reservation != nil {
		s.reservation.stop()
		s.reservation.timer.Stop()
		s.reservation.cancel()
	}
	streams := make([]*relayClientStream, 0, len(s.streams))
	for stream := range s.streams {
		streams = append(streams, stream)
	}
	s.mu.Unlock()
	for _, stream := range streams {
		_ = stream.Stream.Reset()
		_ = stream.Reset()
	}
}

type relayHopKey struct{}
type circuitDialKey struct{}

type relayClientHost struct {
	host.Host
	owner *relayClientScope
}

func (h *relayClientHost) NewStream(ctx context.Context, id peer.ID, ids ...protocol.ID) (network.Stream, error) {
	source, _ := ctx.Value(relayHopKey{}).(*relaySource)
	if !h.owner.allowed() || source == nil || source.conn.RemotePeer() != id || !source.allowed() || len(ids) != 1 || ids[0] != proto.ProtoIDv2Hop {
		return nil, ErrNoIntroduction
	}
	// The selected physical connection is exact. Neither the host's peerstore
	// nor a second connection to the relay can silently replace its authority.
	stream, err := source.conn.NewStream(network.WithNoDial(ctx, "introduced relay connection"))
	if err != nil {
		return nil, err
	}
	stop := watchStream(ctx, stream)
	_, err = msmux.SelectOneOf(ids, stream)
	stop()
	if err == nil {
		err = stream.SetProtocol(ids[0])
	}
	if err != nil {
		_ = stream.Reset()
		return nil, err
	}
	wrapped, err := h.owner.wrap(stream, source.ctx)
	if err != nil {
		return nil, err
	}
	if session, ok := ctx.Value(circuitDialKey{}).(*circuitSession); ok {
		wrapped.setOperation(watchStream(session.operation, stream))
		session.hop = wrapped
	} else {
		wrapped.setOperation(watchStream(ctx, stream))
	}
	return wrapped, nil
}

func (h *relayClientHost) SetStreamHandler(id protocol.ID, handler network.StreamHandler) {
	if id != proto.ProtoIDv2Stop {
		return
	}
	h.Host.SetStreamHandler(id, func(stream network.Stream) {
		address := stream.Conn().RemoteMultiaddr().Encapsulate(ma.StringCast("/p2p/" + stream.Conn().RemotePeer().String() + "/p2p-circuit"))
		source := h.owner.source(address, true)
		if !h.owner.allowed() || source == nil || !h.owner.r.admit() {
			_ = stream.Reset()
			return
		}
		defer h.owner.r.release()
		h.owner.mu.Lock()
		reservation := h.owner.reservation
		h.owner.mu.Unlock()
		if reservation == nil || reservation.source != source {
			_ = stream.Reset()
			return
		}
		wrapped, err := h.owner.wrap(stream, reservation.ctx)
		if err != nil {
			return
		}
		timer := time.AfterFunc(requestTimeout, func() { _ = wrapped.Reset() })
		defer timer.Stop()
		handler(wrapped)
	})
}

type relayClientStream struct {
	network.Stream
	owner         *relayClientScope
	ctx           context.Context
	stop          func()
	stopOperation func()
	operationMu   sync.Mutex
	closed        bool
	once          sync.Once
	err           error
}

func (s *relayClientScope) wrap(stream network.Stream, ctx context.Context) (*relayClientStream, error) {
	s.r.mu.Lock()
	if s.r.closing || ctx.Err() != nil {
		s.r.mu.Unlock()
		_ = stream.Reset()
		return nil, ErrNotRunning
	}
	s.r.wg.Add(1)
	s.r.mu.Unlock()
	wrapped := &relayClientStream{Stream: stream, owner: s, ctx: ctx, stop: watchStream(ctx, stream), stopOperation: func() {}}
	s.mu.Lock()
	if s.closed || len(s.streams) >= policy.MaxStreams {
		s.mu.Unlock()
		wrapped.stop()
		s.r.wg.Done()
		_ = stream.Reset()
		return nil, ErrBusy
	}
	s.streams[wrapped] = struct{}{}
	s.mu.Unlock()
	return wrapped, nil
}

func (s *relayClientStream) finish(closeStream func() error) error {
	s.once.Do(func() {
		s.stop()
		s.operationMu.Lock()
		s.closed = true
		s.operationMu.Unlock()
		s.detachOperation()
		s.err = closeStream()
		s.owner.mu.Lock()
		delete(s.owner.streams, s)
		s.owner.mu.Unlock()
		s.owner.r.wg.Done()
	})
	return s.err
}

func (s *relayClientStream) setOperation(stop func()) {
	s.operationMu.Lock()
	defer s.operationMu.Unlock()
	if s.closed {
		stop()
	} else {
		s.stopOperation = stop
	}
}

func (s *relayClientStream) detachOperation() {
	s.operationMu.Lock()
	stop := s.stopOperation
	s.stopOperation = func() {}
	s.operationMu.Unlock()
	stop()
}

func (s *relayClientStream) Close() error { return s.finish(s.Stream.Close) }
func (s *relayClientStream) Reset() error { return s.finish(s.Stream.Reset) }
func (s *relayClientStream) ResetWithError(code network.StreamErrorCode) error {
	return s.finish(func() error { return s.Stream.ResetWithError(code) })
}
func (s *relayClientStream) allowed() bool {
	return s.owner.allowed() && s.ctx.Err() == nil && !s.Conn().IsClosed() && s.owner.r.gater.permitsRoute(s.Conn().RemoteMultiaddr(), s.Conn().LocalMultiaddr())
}
func (s *relayClientStream) Read(data []byte) (int, error) {
	if !s.allowed() {
		_ = s.Reset()
		return 0, ErrDialPolicy
	}
	return s.Stream.Read(data)
}
func (s *relayClientStream) Write(data []byte) (int, error) {
	if !s.allowed() {
		_ = s.Reset()
		return 0, ErrDialPolicy
	}
	return s.Stream.Write(data)
}

var _ relaySourceStore = (*addressbook.Book)(nil)
