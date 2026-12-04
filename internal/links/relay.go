package links

import (
	"context"
	"sync"
	"time"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"
	pb "github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/pb"
	"github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/proto"
	"github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/relay"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
	"github.com/tanzir71/beacon/internal/links/policy"
)

type relayScope struct {
	r            *serviceScope
	sdk          *relay.Relay
	resources    relay.Resources
	mu           sync.Mutex
	closed       bool
	running      bool
	streams      map[*relayStream]struct{}
	reservations int
	circuits     int
	refused      uint64
	bytes        uint64
}

func (s *Service) prepareRelay(r *serviceScope) error {
	if !r.gater.lighthouse.Has(lighthouse.Relay) {
		return nil
	}
	resources := relay.DefaultResources()
	resources.MaxReservations = r.gater.connectionCapacity()
	resources.MaxCircuits = 4 // Leave room within the existing eight-stream peer cap.
	resources.MaxReservationsPerIP, resources.MaxReservationsPerASN = 8, 32
	resources.ReservationTTL, resources.BufferSize = time.Hour, 2048
	limits := policy.RelayTransfers()
	resources.Limit = &relay.RelayLimit{Duration: time.Duration(limits.LifetimeMillis) * time.Millisecond, Data: limits.BytesPerDirection}
	owner := &relayScope{r: r, resources: resources, streams: make(map[*relayStream]struct{})}
	sdk, err := relay.New(&relayHost{Host: r.h, owner: owner}, relay.WithResources(resources), relay.WithACL(owner), relay.WithMetricsTracer(owner))
	if err != nil {
		return err
	}
	owner.sdk = sdk
	r.relay = owner
	r.gater.relayReady.Store(true)
	return nil
}

func (s *relayScope) accepts(id peer.ID, address ma.Multiaddr) bool {
	return s.r.ctx.Err() == nil && s.r.gater.publicRelay() && s.r.gater.permitsRoute(address) && s.r.gater.connectionAllowed(id, address)
}

func (s *relayScope) AllowReserve(id peer.ID, address ma.Multiaddr) bool {
	return s.accepts(id, address)
}

func (s *relayScope) AllowConnect(src peer.ID, address ma.Multiaddr, dest peer.ID) bool {
	if !s.accepts(src, address) {
		return false
	}
	for _, connection := range s.r.h.Network().ConnsToPeer(dest) {
		if !connection.IsClosed() && s.accepts(dest, connection.RemoteMultiaddr()) {
			return true
		}
	}
	return false
}

func (s *relayScope) wrap(stream network.Stream, hop bool) (*relayStream, error) {
	if stream.Conn().IsClosed() || !s.accepts(stream.Conn().RemotePeer(), stream.Conn().RemoteMultiaddr()) {
		_ = stream.Reset()
		return nil, ErrNoIntroduction
	}
	s.r.mu.Lock()
	if s.r.closing || s.r.ctx.Err() != nil {
		s.r.mu.Unlock()
		_ = stream.Reset()
		return nil, ErrNotRunning
	}
	s.r.wg.Add(1)
	s.r.mu.Unlock()
	wrapped := &relayStream{Stream: stream, owner: s, hop: hop, stop: watchStream(s.r.gater.publicContext, stream)}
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

func (s *relayScope) close() {
	s.r.gater.relayReady.Store(false)
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	streams := make([]*relayStream, 0, len(s.streams))
	for stream := range s.streams {
		streams = append(streams, stream)
	}
	s.mu.Unlock()
	for _, stream := range streams {
		_ = stream.Stream.Reset() // Interrupt a concurrent graceful Close before joining it.
		_ = stream.Reset()
	}
	_ = s.sdk.Close()
}

type relayHost struct {
	host.Host
	owner *relayScope
}

func (h *relayHost) SetStreamHandler(id protocol.ID, handler network.StreamHandler) {
	if id != proto.ProtoIDv2Hop {
		return
	}
	h.Host.SetStreamHandler(id, func(stream network.Stream) {
		if !h.owner.accepts(stream.Conn().RemotePeer(), stream.Conn().RemoteMultiaddr()) || !h.owner.r.admit() {
			_ = stream.Reset()
			return
		}
		defer h.owner.r.release()
		wrapped, err := h.owner.wrap(stream, true)
		if err != nil {
			return
		}
		// Only the control handshake owns this timeout. The SDK's proxy workers
		// retain their stream/permission lifetime and bounded circuit deadline.
		timer := time.AfterFunc(requestTimeout, func() {
			_ = wrapped.Stream.Reset()
			_ = wrapped.Reset()
		})
		defer timer.Stop()
		defer func() {
			if recover() != nil {
				_ = wrapped.Reset()
				if h.owner.r.ctx.Err() == nil {
					select {
					case h.owner.r.failures <- i18n.Errorf("lighthouse.errorWorker"):
					default:
					}
				}
			}
		}()
		handler(wrapped)
	})
}

// The maintained relay may open only the STOP protocol to an already connected
// destination. It gets no resolver, bootstrap or independent dial authority.
func (h *relayHost) NewStream(ctx context.Context, id peer.ID, ids ...protocol.ID) (network.Stream, error) {
	if !h.owner.r.gater.publicRelay() || len(ids) != 1 || ids[0] != proto.ProtoIDv2Stop {
		return nil, ErrNoIntroduction
	}
	op, cancel := context.WithTimeout(ctx, requestTimeout)
	stop := context.AfterFunc(h.owner.r.gater.publicContext, cancel)
	defer func() { stop(); cancel() }()
	stream, err := h.Host.NewStream(network.WithNoDial(op, "session relay destination"), id, ids...)
	if err != nil {
		return nil, err
	}
	return h.owner.wrap(stream, false)
}

type relayStream struct {
	network.Stream
	owner           *relayScope
	stop            func()
	once            sync.Once
	err             error
	hop             bool
	bulkMu          sync.Mutex
	controlComplete bool
	closed          bool
	bulkContext     context.Context
	bulkCancel      context.CancelFunc
	bulkStop        func()
	bulkRelease     func()
}

// The pinned SDK sets only the HOP read deadline during admission. After both
// accepted handshakes it clears STOP's handshake deadline and installs the
// absolute circuit deadline on both endpoints, immediately before forwarding.
// This trusted boundary activates bulk credit without inspecting/re-encoding
// protobuf or changing the SDK's wire protocol. Reservation control never does.
func (s *relayStream) SetDeadline(at time.Time) error {
	s.bulkMu.Lock()
	if at.IsZero() {
		if !s.hop {
			s.controlComplete = true
		}
		s.bulkMu.Unlock()
		return s.Stream.SetDeadline(at)
	}
	if s.closed {
		s.bulkMu.Unlock()
		return ErrNotRunning
	}
	if (s.hop || s.controlComplete) && s.bulkRelease == nil {
		maximum := time.Now().Add(time.Duration(policy.RelayTransfers().LifetimeMillis) * time.Millisecond)
		if at.After(maximum) {
			at = maximum
		}
		ctx, cancel := context.WithDeadline(s.owner.r.gater.publicContext, at)
		release, err := s.owner.r.gater.beginRelayTransfer(ctx, s.Conn(), s.owner.resources.Limit.Data)
		if err != nil {
			cancel()
			s.bulkMu.Unlock()
			_ = s.Reset() // The SDK ignores SetDeadline errors; close admission.
			return err
		}
		s.bulkContext, s.bulkCancel, s.bulkRelease = ctx, cancel, release
		s.bulkStop = watchStream(ctx, s.Stream)
	}
	s.bulkMu.Unlock()
	return s.Stream.SetDeadline(at)
}

func (s *relayStream) finish(closeStream func() error) error {
	s.once.Do(func() {
		s.stop()
		s.bulkMu.Lock()
		s.closed = true
		cancel, stop, release := s.bulkCancel, s.bulkStop, s.bulkRelease
		s.bulkMu.Unlock()
		if stop != nil {
			stop()
		}
		if cancel != nil {
			cancel()
		}
		if release != nil {
			release()
		}
		s.err = closeStream()
		s.owner.mu.Lock()
		delete(s.owner.streams, s)
		s.owner.mu.Unlock()
		s.owner.r.wg.Done()
	})
	return s.err
}

func (s *relayStream) Close() error { return s.finish(s.Stream.Close) }
func (s *relayStream) Reset() error { return s.finish(s.Stream.Reset) }
func (s *relayStream) ResetWithError(code network.StreamErrorCode) error {
	return s.finish(func() error { return s.Stream.ResetWithError(code) })
}

func (s *relayStream) allowed() bool {
	s.bulkMu.Lock()
	active := s.bulkContext == nil || s.bulkContext.Err() == nil
	s.bulkMu.Unlock()
	return active && !s.Conn().IsClosed() && s.owner.accepts(s.Conn().RemotePeer(), s.Conn().RemoteMultiaddr())
}

func (s *relayStream) Read(data []byte) (int, error) {
	if !s.allowed() {
		_ = s.Reset()
		return 0, ErrDialPolicy
	}
	n, err := s.Stream.Read(data)
	if !s.allowed() {
		_ = s.Reset()
		return 0, ErrDialPolicy
	}
	return n, err
}

func (s *relayStream) Write(data []byte) (int, error) {
	if !s.allowed() {
		_ = s.Reset()
		return 0, ErrDialPolicy
	}
	return s.Stream.Write(data)
}

func (s *relayScope) RelayStatus(enabled bool) { s.mu.Lock(); s.running = enabled; s.mu.Unlock() }
func (s *relayScope) ConnectionOpened()        { s.mu.Lock(); s.circuits++; s.mu.Unlock() }
func (s *relayScope) ConnectionClosed(time.Duration) {
	s.mu.Lock()
	s.circuits--
	s.mu.Unlock()
}
func (s *relayScope) ReservationAllowed(renewal bool) {
	if !renewal {
		s.mu.Lock()
		s.reservations++
		s.mu.Unlock()
	}
}
func (s *relayScope) ReservationClosed(count int) {
	s.mu.Lock()
	s.reservations -= count
	s.mu.Unlock()
}
func (s *relayScope) ConnectionRequestHandled(status pb.Status)  { s.requestHandled(status) }
func (s *relayScope) ReservationRequestHandled(status pb.Status) { s.requestHandled(status) }
func (s *relayScope) requestHandled(status pb.Status) {
	if status != pb.Status_OK {
		s.mu.Lock()
		s.refused++
		s.mu.Unlock()
	}
}
func (s *relayScope) BytesTransferred(count int) {
	if count > 0 {
		s.mu.Lock()
		s.bytes += uint64(count)
		s.mu.Unlock()
	}
}

func (s *relayScope) snapshot() lighthouse.RelaySnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.resources
	return lighthouse.RelaySnapshot{Available: !s.closed && s.running && s.r.gater.publicRelay(), Reservations: max(0, s.reservations), Circuits: max(0, s.circuits), Refused: s.refused, Bytes: s.bytes,
		Limits: lighthouse.RelayLimits{Reservations: r.MaxReservations, ReservationsIP: r.MaxReservationsPerIP, ReservationsASN: r.MaxReservationsPerASN,
			ReservationSecs: int64(r.ReservationTTL / time.Second), CircuitsPerPeer: r.MaxCircuits, CircuitSecs: int64(r.Limit.Duration / time.Second), BytesPerDirection: r.Limit.Data, BufferBytes: r.BufferSize}}
}
