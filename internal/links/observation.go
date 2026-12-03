package links

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/libp2p/go-libp2p/core/event"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/peerstore"
	"github.com/libp2p/go-libp2p/core/protocol"
	logging "github.com/libp2p/go-libp2p/gologshim"
	"github.com/libp2p/go-libp2p/p2p/host/eventbus"
	"github.com/libp2p/go-libp2p/p2p/protocol/autonatv2"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
	"github.com/tanzir71/beacon/internal/links/policy"
)

var observationLog = logging.Logger("beacon/observation")

type observationScope struct {
	s            *Service
	r            *serviceScope
	sdk          *autonatv2.AutoNAT
	dialer       *observationDialer
	closeOnce    sync.Once
	ctx          context.Context
	cancel       context.CancelFunc
	workers      sync.WaitGroup
	sub          event.Subscription
	mu           sync.Mutex
	identified   *identifiedObservation
	claimSource  *identifiedObservation
	probe        *observationProbe
	result       lighthouse.AddressObservation
	resultSource *observationSource
	next         time.Time
	plan         observationPlan // protected by mu
}

func (s *Service) prepareObservation(r *serviceScope) error {
	if s.opts.AllowWAN == nil {
		return nil
	}
	if _, ok := s.opts.Records.(observationRecords); !ok {
		if r.gater.lighthouse.Has(lighthouse.Observation) {
			return lighthouse.ErrRole
		}
		return nil
	}
	ctx, cancel := context.WithCancel(r.ctx)
	o := &observationScope{s: s, r: r, ctx: ctx, cancel: cancel}
	sub, err := r.h.EventBus().Subscribe(new(event.EvtPeerIdentificationCompleted), eventbus.BufSize(r.gater.connectionCapacity()))
	if err != nil {
		cancel()
		return err
	}
	o.sub = sub
	var dialer host.Host = observationBlockedDialer{r.h}
	if r.gater.lighthouse.Has(lighthouse.Observation) {
		var err error
		o.dialer, err = newObservationDialer(s, r)
		if err != nil {
			_ = sub.Close()
			cancel()
			return err
		}
		dialer = o.dialer
	}
	limits := policy.Exchange()
	// Provider-internal candidates are needed on Beacon paths. The serving
	// handler still requires the exact current signed peer/IP/address and one
	// scoped callback receipt; the SDK gets no general private-range dial right.
	options := []autonatv2.AutoNATOption{autonatv2.WithServerRateLimit(limits.RequestsGlobal, limits.RequestsPerPeer, 1, 1), autonatv2.AllowPrivateAddrs}
	an, err := autonatv2.New(dialer, options...)
	if err != nil {
		_ = dialer.Close()
		_ = sub.Close()
		cancel()
		return err
	}
	o.sdk = an
	if err := an.Start(&observationHost{Host: r.h, owner: o}); err != nil {
		an.Close()
		_ = sub.Close()
		cancel()
		return err
	}
	r.observation = o
	if o.dialer != nil {
		r.gater.observationReady.Store(true)
	}
	return nil
}

func (o *observationScope) close() {
	o.closeOnce.Do(func() {
		o.r.gater.observationReady.Store(false)
		o.cancel()
		o.workers.Wait()
		_ = o.sub.Close()
		o.sdk.Close()
	})
}

type observationBlockedDialer struct{ host.Host }

func (observationBlockedDialer) Close() error { return nil }
func (observationBlockedDialer) Connect(context.Context, peer.AddrInfo) error {
	return ErrNoIntroduction
}
func (observationBlockedDialer) NewStream(context.Context, peer.ID, ...protocol.ID) (network.Stream, error) {
	return nil, ErrNoIntroduction
}

type observationHost struct {
	host.Host
	owner *observationScope
}

func (h *observationHost) SetStreamHandler(id protocol.ID, handler network.StreamHandler) {
	switch id {
	case autonatv2.DialProtocol:
		if h.owner.dialer == nil {
			return
		}
		h.Host.SetStreamHandler(id, h.owner.dialer.guard(handler))
	case autonatv2.DialBackProtocol:
		h.Host.SetStreamHandler(id, h.owner.guardCallback(handler))
	default:
		h.Host.SetStreamHandler(id, handler)
	}
}

func (h *observationHost) NewStream(ctx context.Context, id peer.ID, ids ...protocol.ID) (network.Stream, error) {
	return h.owner.openRequest(ctx, id, ids...)
}

func (h *observationHost) Peerstore() peerstore.Peerstore {
	return observationPeerstore{Peerstore: h.Host.Peerstore(), g: h.owner.r.gater}
}

type observationPeerstore struct {
	peerstore.Peerstore
	g *lanGater
}

func (p observationPeerstore) SupportsProtocols(id peer.ID, ids ...protocol.ID) ([]protocol.ID, error) {
	supported, err := p.Peerstore.SupportsProtocols(id, ids...)
	// The SDK's Identify subscriber can run before our audience classification
	// subscriber. Retain the independently admitted observation role here; the
	// probe owner still requires current delivery-family proof before requesting.
	if err == nil && p.g.observationSource(id) == nil {
		supported = slices.DeleteFunc(supported, func(id protocol.ID) bool { return id == autonatv2.DialProtocol })
	}
	return supported, err
}
