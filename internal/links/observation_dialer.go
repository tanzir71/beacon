package links

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/peerstore"
	"github.com/libp2p/go-libp2p/core/protocol"
	"github.com/libp2p/go-libp2p/p2p/host/peerstore/pstoremem"
	"github.com/libp2p/go-libp2p/p2p/protocol/autonatv2"
	ma "github.com/multiformats/go-multiaddr"
	msmux "github.com/multiformats/go-multistream"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
	"github.com/tanzir71/beacon/internal/links/policy"
)

type observationRecords interface {
	Record(context.Context, string, time.Time) ([]byte, error)
	ReserveDial(context.Context, []byte, time.Time) (*addressbook.DialReservation, error)
	DialSucceeded(context.Context, *addressbook.DialReservation) error
}

// The maintained AutoNAT server requires a separate host to ensure a genuine
// callback rather than reusing its request connection. This host has no listener,
// resolver, bootstrap or independent resource/traffic allowance. Its only dial
// authority belongs to one currently admitted, signed request at a time.
type observationDialer struct {
	host.Host
	s          *Service
	r          *serviceScope
	g          *lanGater
	store      observationRecords
	permission lighthouse.Grant
	busy       chan struct{}
	mu         sync.Mutex
	active     *observationDialback
	closed     bool
	peers      peerstore.Peerstore
	closeOnce  sync.Once
	closeErr   error
}

type observationDialback struct {
	ctx          context.Context
	cancel       context.CancelFunc
	id           peer.ID
	wire         []byte
	addresses    map[string]bool
	receipt      *addressbook.DialReservation
	connecting   bool
	acknowledged atomic.Bool
}

// The main Run is the sole owner of the shared resource manager. Closing the
// AutoNAT child retires its scopes without closing the main host's manager.
type borrowedResourceManager struct{ network.ResourceManager }

func (borrowedResourceManager) Close() error { return nil }

func newObservationDialer(s *Service, r *serviceScope) (*observationDialer, error) {
	permission := r.gater.lighthouse
	store, ok := s.opts.Records.(observationRecords)
	if !ok || !permission.Has(lighthouse.Observation) || r.ctx.Err() != nil || r.gater.publicContext == nil || r.gater.publicContext.Err() != nil {
		return nil, ErrNoIntroduction
	}
	g := &lanGater{lifetime: r.gater.publicContext, prefixes: r.gater.prefixes, allowOutbound: r.gater.allowOutbound,
		allowWAN: func() bool { return r.gater.publicObservation() }, traffic: s.opts.Traffic}
	peers, err := pstoremem.NewPeerstore(pstoremem.WithMaxAddresses(r.gater.peerCapacity()*maxAddresses),
		pstoremem.WithMaxAddressesPerPeer(maxAddresses), pstoremem.WithMaxSignedPeerRecords(r.gater.peerCapacity()),
		pstoremem.WithMaxProtocols(32))
	if err != nil {
		return nil, err
	}
	child, err := newObservationCallbackHost(s, r, g, peers)
	if err != nil {
		_ = peers.Close()
		return nil, err
	}
	return &observationDialer{Host: child, s: s, r: r, g: g, store: store, permission: permission, busy: make(chan struct{}, 1), peers: peers}, nil
}

// guard scopes the SDK's existing protocol handler. Merely supplying an unsigned
// protobuf address or matching an IP cannot create callback dial authority.
func (d *observationDialer) guard(handler network.StreamHandler) network.StreamHandler {
	return func(stream network.Stream) {
		if !d.permission.Has(lighthouse.Observation) || !d.r.gater.publicObservation() || d.r.ctx.Err() != nil || !d.r.gater.permitsRoute(stream.Conn().RemoteMultiaddr(), stream.Conn().LocalMultiaddr()) || !d.r.gater.connectionAllowed(stream.Conn().RemotePeer(), stream.Conn().RemoteMultiaddr(), stream.Conn().LocalMultiaddr()) || !d.r.admit() {
			_ = stream.Reset()
			return
		}
		defer d.r.release()
		select {
		case d.busy <- struct{}{}:
		default:
			_ = stream.Reset()
			return
		}
		defer func() { <-d.busy }()
		ctx, cancel := context.WithTimeout(d.r.ctx, requestTimeout)
		stopPermission := context.AfterFunc(d.permission.Context, cancel)
		stopStream := watchStream(ctx, stream)
		defer func() { stopStream(); stopPermission(); cancel() }()
		public, err := transportNostrKey(stream.Conn().RemotePublicKey())
		if err != nil || !d.s.exchangeBudget.request(stream.Conn().RemotePeer(), time.Now()) {
			_ = stream.Reset()
			return
		}
		wire, err := d.store.Record(ctx, public, time.Now())
		if err != nil || len(wire) == 0 {
			_ = stream.Reset()
			return
		}
		info, proof, _, err := recordIntroduction(wire, time.Now())
		observed, _, valid := policy.DirectEndpoint(stream.Conn().RemoteMultiaddr())
		if err != nil || !valid || info.ID != stream.Conn().RemotePeer() || proof.PublicKey != public {
			_ = stream.Reset()
			return
		}
		addresses := make(map[string]bool)
		for _, address := range info.Addrs {
			endpoint, _, valid := policy.DirectEndpoint(address)
			if valid && endpoint.Addr() == observed.Addr() && d.g.permitsRoute(address) {
				addresses[address.String()] = true
			}
		}
		if len(addresses) == 0 {
			_ = stream.Reset()
			return
		}
		operation := &observationDialback{ctx: ctx, cancel: cancel, id: info.ID, wire: wire, addresses: addresses}
		d.mu.Lock()
		if d.closed || d.active != nil || ctx.Err() != nil {
			d.mu.Unlock()
			_ = stream.Reset()
			return
		}
		d.active = operation
		d.mu.Unlock()
		defer func() {
			// Stop the stream's cancellation watch in the outer defer before
			// cancelling its context. A successful QUIC Close can still have
			// queued response bytes; a late Reset would discard that response.
			_ = d.Host.Network().ClosePeer(operation.id)
			d.mu.Lock()
			if d.active == operation {
				d.active = nil
			}
			d.mu.Unlock()
		}()
		handler(stream)
		observationLog.Debug("callback request completed", "acknowledged", operation.acknowledged.Load(), "traffic", d.s.opts.Traffic.Snapshot())
		if operation.acknowledged.Load() && ctx.Err() == nil && d.permission.Has(lighthouse.Observation) {
			d.mu.Lock()
			receipt := operation.receipt
			d.mu.Unlock()
			if receipt != nil {
				_ = d.store.DialSucceeded(ctx, receipt)
			}
		}
	}
}

func (d *observationDialer) Network() network.Network {
	return &observationDialNetwork{Network: d.Host.Network(), owner: d}
}

type observationDialNetwork struct {
	network.Network
	owner *observationDialer
}

func (n *observationDialNetwork) CanDial(id peer.ID, address ma.Multiaddr) bool {
	d := n.owner
	d.mu.Lock()
	defer d.mu.Unlock()
	op := d.active
	return !d.closed && d.permission.Has(lighthouse.Observation) && op != nil && op.ctx.Err() == nil && op.id == id && address != nil && op.addresses[address.String()]
}

// Connect re-reads the SDK's single selected callback address, then uses the
// exact persisted signed-record reservation and the ordinary guarded transport.
func (d *observationDialer) Connect(ctx context.Context, info peer.AddrInfo) error {
	d.mu.Lock()
	op := d.active
	if d.closed || !d.permission.Has(lighthouse.Observation) || op == nil || op.ctx.Err() != nil || op.id != info.ID || op.connecting {
		d.mu.Unlock()
		return ErrNoIntroduction
	}
	op.connecting = true
	d.mu.Unlock()
	addresses := d.Host.Peerstore().Addrs(info.ID)
	if len(info.Addrs) != 0 || len(addresses) != 1 || !d.Network().CanDial(info.ID, addresses[0]) {
		return ErrNoIntroduction
	}
	owned, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(op.ctx, cancel)
	defer func() { stop(); cancel() }()
	receipt, err := d.store.ReserveDial(owned, op.wire, time.Now())
	if err != nil {
		return err
	}
	if !receipt.Granted() {
		return ErrNoIntroduction
	}
	d.mu.Lock()
	op.receipt = receipt
	d.mu.Unlock()
	exact := peer.AddrInfo{ID: info.ID, Addrs: addresses}
	revoke, err := d.g.authorize(owned, exact, dialSignedRecord, op.wire, receipt)
	if err != nil {
		return err
	}
	defer revoke()
	err = d.Host.Connect(owned, exact)
	observationLog.Debug("callback connection completed", "error", err, "traffic", d.s.opts.Traffic.Snapshot())
	return err
}

// NewStream cannot create another connection or request a different protocol.
func (d *observationDialer) NewStream(ctx context.Context, id peer.ID, protocols ...protocol.ID) (network.Stream, error) {
	d.mu.Lock()
	op := d.active
	allowed := !d.closed && d.permission.Has(lighthouse.Observation) && op != nil && op.ctx.Err() == nil && op.id == id && len(protocols) == 1 && protocols[0] == autonatv2.DialBackProtocol
	d.mu.Unlock()
	if !allowed {
		return nil, ErrNoIntroduction
	}
	owned, cancel := context.WithCancel(ctx)
	stopOperation := context.AfterFunc(op.ctx, cancel)
	stream, err := d.Host.Network().NewStream(network.WithNoDial(owned, "signed AutoNAT callback"), id)
	if err != nil {
		stopOperation()
		cancel()
		return nil, err
	}
	watch := watchStream(owned, stream)
	stop := func() { watch(); stopOperation(); cancel() }
	_, err = msmux.SelectOneOf(protocols, stream)
	if err == nil {
		err = stream.SetProtocol(autonatv2.DialBackProtocol)
	}
	if err != nil {
		stop()
		_ = stream.Reset()
		return nil, err
	}
	return &observationACKStream{Stream: stream, operation: op, stop: stop}, nil
}

type observationACKStream struct {
	network.Stream
	operation *observationDialback
	stop      func()
	once      sync.Once
}

func (s *observationACKStream) Close() error { s.once.Do(s.stop); return s.Stream.Close() }
func (s *observationACKStream) Reset() error { s.once.Do(s.stop); return s.Stream.Reset() }

func (s *observationACKStream) Read(data []byte) (int, error) {
	n, err := s.Stream.Read(data)
	if n > 0 {
		s.operation.acknowledged.Store(true)
	}
	return n, err
}

func (d *observationDialer) Close() error {
	d.closeOnce.Do(func() {
		d.mu.Lock()
		d.closed = true
		if d.active != nil {
			d.active.cancel()
		}
		d.mu.Unlock()
		d.closeErr = errors.Join(d.Host.Close(), d.peers.Close())
	})
	return d.closeErr
}

var _ host.Host = (*observationDialer)(nil)
