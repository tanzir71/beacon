package links

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/libp2p/go-libp2p/core/event"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"
	"github.com/libp2p/go-libp2p/p2p/protocol/autonatv2"
	ma "github.com/multiformats/go-multiaddr"
	manet "github.com/multiformats/go-multiaddr/net"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
	"github.com/tanzir71/beacon/internal/links/policy"
)

type identifiedObservation struct {
	source  *observationSource
	conn    network.Conn
	address ma.Multiaddr
	at      time.Time
}

type observationProbe struct {
	ctx        context.Context
	cancel     context.CancelFunc
	callback   *observationCallback
	source     *observationSource
	stopSource func() bool
}

func (o *observationScope) start() {
	o.workers.Add(1)
	o.r.wg.Add(1)
	go func() {
		defer o.workers.Done()
		defer o.r.wg.Done()
		defer func() {
			if recover() != nil && o.ctx.Err() == nil {
				select {
				case o.r.failures <- i18n.Errorf("lighthouse.errorWorker"):
				default:
				}
			}
		}()
		events := o.sub.Out()
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-o.ctx.Done():
				return
			case value, open := <-events:
				if !open {
					events = nil
					continue
				}
				if identified, ok := value.(event.EvtPeerIdentificationCompleted); ok {
					o.rememberIdentify(identified)
				}
			case <-tick.C:
			}
			if o.ctx.Err() != nil {
				return
			}
			o.check()
		}
	}()
}

func (o *observationScope) rememberIdentify(value event.EvtPeerIdentificationCompleted) {
	if value.Conn == nil || value.Conn.IsClosed() || value.Peer != value.Conn.RemotePeer() {
		return
	}
	source := o.r.gater.observationSourceAt(value.Peer, value.Conn.RemoteMultiaddr())
	endpoint, _, valid := policy.DirectEndpoint(value.ObservedAddr)
	if source == nil || !valid || !endpoint.Addr().IsGlobalUnicast() || len(value.ObservedAddr.String()) > maxAddressLength {
		return
	}
	if !o.s.observationPrivateForTest && !manet.IsPublicAddr(value.ObservedAddr) {
		approved := false
		if lists := o.r.gater.topologyLists.Load(); lists != nil {
			for _, authority := range lists.authorities {
				approved = approved || authority.AcceptsObservation(source.public, value.Conn.RemoteMultiaddr(), endpoint.Addr(), time.Now())
			}
		}
		if !approved {
			return
		}
	}
	if session := o.r.gater.outgoingSession(value.Conn.RemoteMultiaddr()); session == nil || session.id != source.id {
		return
	}
	o.mu.Lock()
	o.identified = &identifiedObservation{source: source, conn: value.Conn, address: value.ObservedAddr, at: time.Now()}
	o.r.gater.rememberTopologyObserver(o.ctx, *o.identified)
	_, trustedBeacon := o.r.gater.nativeBeaconProof(source.public, value.Conn.RemoteMultiaddr(), time.Now())
	if trustedBeacon {
		// Candidates still require an actual owned listening socket below. An
		// Identify address is not an AutoNAT reachability/port-mapping result.
		o.claimSource = o.identified
	}
	o.mu.Unlock()
	if trustedBeacon && o.r.exchange != nil {
		select {
		case o.r.exchange.addressChanges <- struct{}{}:
		default:
		}
	}
	// Fresh Identify can make a session-approved incoming source eligible. Wake
	// its existing bounded owner; the persisted dial scheduler still owns retries.
	select {
	case o.r.routingWake <- struct{}{}:
	default:
	}
}

func (o *observationScope) candidates(observed *identifiedObservation) []ma.Multiaddr {
	if observed == nil || observed.conn.IsClosed() || observed.source.ctx.Err() != nil {
		return nil
	}
	endpoint, protocol, valid := policy.DirectEndpoint(observed.address)
	if !valid {
		return nil
	}
	var result []ma.Multiaddr
	appendUnique := func(address ma.Multiaddr) {
		result = addObservationCandidate(result, address)
	}
	local, localProtocol, localValid := policy.DirectEndpoint(observed.conn.LocalMultiaddr())
	for _, address := range o.r.h.Network().ListenAddresses() {
		owned, ownedProtocol, valid := policy.DirectEndpoint(address)
		if !valid || !owned.Addr().IsGlobalUnicast() {
			continue
		}
		if owned.Addr() == endpoint.Addr() {
			appendUnique(address)
		}
		// An observed translated endpoint is useful only when the actual
		// connection uses a listening socket, never an ephemeral TCP port.
		if localValid && localProtocol == protocol && ownedProtocol == protocol && owned.Port() == local.Port() {
			appendUnique(observed.address)
		}
	}
	return result
}

func (o *observationScope) publicationCandidates() []ma.Multiaddr {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.ctx.Err() != nil || o.claimSource == nil || o.claimSource.source.ctx.Err() != nil || o.claimSource.conn.IsClosed() {
		return nil
	}
	if !o.r.gater.ordinaryWANAllowed() && o.r.gater.connectionFamily(o.claimSource.conn.RemotePeer(), o.claimSource.conn.RemoteMultiaddr(), o.claimSource.conn.LocalMultiaddr()) != "beacon" {
		return nil
	}
	return o.candidates(o.claimSource)
}

func (o *observationScope) check() {
	if o.r.exchange == nil || o.s.opts.AllowWAN == nil {
		return
	}
	o.mu.Lock()
	observed := o.identified
	due := !time.Now().Before(o.next)
	o.mu.Unlock()
	if !due || !o.observationAllowed(observed) {
		return
	}
	if own, _ := o.r.exchange.current(); len(own) == 0 {
		return
	}
	candidates := o.candidates(observed)
	if len(candidates) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(o.ctx, requestTimeout)
	stopIdentified := context.AfterFunc(observed.source.ctx, cancel)
	defer func() { stopIdentified(); cancel() }()
	operation := &observationProbe{ctx: ctx, cancel: cancel}
	o.mu.Lock()
	o.claimSource = observed
	o.probe = operation
	requests := o.plan.requests(observed.conn.ID(), candidates)
	o.result = lighthouse.AddressObservation{Available: true, State: "checking", ObservedAddress: observed.address.String(), ObservedAt: observed.at.Unix()}
	o.resultSource = nil
	o.mu.Unlock()
	defer func() {
		o.mu.Lock()
		if o.probe == operation {
			o.probe = nil
		}
		callback, stop := operation.callback, operation.stopSource
		o.mu.Unlock()
		if callback != nil {
			o.r.gater.clearObservationCallback(callback)
		}
		if stop != nil {
			stop()
		}
	}()
	if err := o.r.exchange.refreshPublication(time.Now()); err != nil {
		err = o.r.exchange.storeFailure(ctx, err)
		o.finishProbe(operation, autonatv2.Result{}, err)
		return
	}
	result, err := o.sdk.GetReachability(ctx, requests)
	o.finishProbe(operation, result, err)
}

func (o *observationScope) finishProbe(operation *observationProbe, result autonatv2.Result, err error) {
	observationLog.Debug("address check completed", "reachability", result.Reachability.String(), "refused", result.AllAddrsRefused, "error", err, "traffic", o.s.opts.Traffic.Snapshot())
	o.mu.Lock()
	defer o.mu.Unlock()
	if operation.callback != nil && o.ctx.Err() == nil && operation.source != nil && operation.source.ctx.Err() == nil && !errors.Is(operation.ctx.Err(), context.Canceled) {
		o.plan.complete(result, err)
	}
	o.next = time.Now().Add(2 * time.Minute) // At least the maintained SDK's per-server throttle.
	if errors.Is(err, autonatv2.ErrNoPeers) {
		o.next = time.Now().Add(time.Second)
	}
	o.result.State = "unknown"
	if err != nil || operation.ctx.Err() != nil || operation.source == nil || operation.source.ctx.Err() != nil {
		return
	}
	o.result.Observer = operation.source.public
	o.result.CheckedAt = time.Now().Unix()
	o.result.ValidUntil = time.Now().Add(time.Minute).Unix()
	o.resultSource = operation.source
	if result.AllAddrsRefused {
		o.result.State = "refused"
		return
	}
	if result.Addr != nil {
		o.result.Address = result.Addr.String()
	}
	switch result.Reachability {
	case network.ReachabilityPublic:
		o.result.State = "reachable"
	case network.ReachabilityPrivate:
		o.result.State = "unreachable"
	}
}

func (o *observationScope) openRequest(ctx context.Context, id peer.ID, ids ...protocol.ID) (network.Stream, error) {
	if len(ids) != 1 || ids[0] != autonatv2.DialProtocol || o.ctx.Err() != nil {
		return nil, ErrNoIntroduction
	}
	source := o.r.gater.observationSource(id)
	if source == nil {
		return nil, ErrNoIntroduction
	}
	o.mu.Lock()
	operation := o.probe
	if operation == nil || operation.ctx.Err() != nil || operation.source != nil {
		o.mu.Unlock()
		return nil, ErrNoIntroduction
	}
	operation.source = source
	operation.stopSource = context.AfterFunc(source.ctx, operation.cancel)
	o.mu.Unlock()
	if _, err := o.r.exchange.exchange(operation.ctx, id, 0); err != nil {
		return nil, err
	}
	stream, err := o.r.h.NewStream(network.WithNoDial(ctx, "introduced AutoNAT observer"), id, ids...)
	if err != nil {
		return nil, err
	}
	source = o.r.gater.observationSourceAt(id, stream.Conn().RemoteMultiaddr())
	if source == nil || stream.Conn().IsClosed() || operation.ctx.Err() != nil {
		_ = stream.Reset()
		return nil, ErrNoIntroduction
	}
	local, _, valid := policy.DirectEndpoint(stream.Conn().LocalMultiaddr())
	if !valid {
		_ = stream.Reset()
		return nil, ErrNoIntroduction
	}
	callback := &observationCallback{observationSource: *source, cancel: operation.cancel, address: stream.Conn().RemoteMultiaddr(), localIP: local.Addr()}
	callback.ctx = operation.ctx
	o.mu.Lock()
	operation.stopSource()
	operation.callback, operation.source = callback, source
	operation.stopSource = context.AfterFunc(source.ctx, operation.cancel)
	o.mu.Unlock()
	if !o.r.gater.installObservationCallback(callback) {
		_ = stream.Reset()
		return nil, ErrBusy
	}
	return &observationRequestStream{Stream: stream, stop: watchStream(operation.ctx, stream)}, nil
}

type observationRequestStream struct {
	network.Stream
	stop func()
	once sync.Once
}

func (s *observationRequestStream) Close() error { s.once.Do(s.stop); return s.Stream.Close() }
func (s *observationRequestStream) Reset() error { s.once.Do(s.stop); return s.Stream.Reset() }

func (o *observationScope) guardCallback(handler network.StreamHandler) network.StreamHandler {
	return func(stream network.Stream) {
		ctx := o.r.gater.observationIncoming(stream.Conn().RemotePeer(), stream.Conn().RemoteMultiaddr())
		if ctx == nil || !o.r.admit() {
			_ = stream.Reset()
			return
		}
		defer o.r.release()
		stop := watchStream(ctx, stream)
		defer stop()
		handler(stream)
	}
}

func (o *observationScope) snapshot() lighthouse.AddressObservation {
	o.mu.Lock()
	defer o.mu.Unlock()
	result := o.result
	result.Available = o.ctx.Err() == nil
	if result.State == "" {
		result.State = "unknown"
	}
	if o.s.opts.AllowWAN == nil || !(o.r.gater.ordinaryWANAllowed() || o.r.gater.ordinaryLANAllowed() || o.r.gater.mailboxAllowed()) {
		return lighthouse.AddressObservation{Available: result.Available, State: "blocked"}
	}
	if !o.r.gater.ordinaryWANAllowed() && !o.observationAllowed(o.identified) {
		return lighthouse.AddressObservation{Available: result.Available, State: "unknown"}
	}
	if result.State != "checking" && (o.resultSource == nil || o.resultSource.ctx.Err() != nil || time.Now().Unix() >= result.ValidUntil) {
		result.State = "unknown"
		result.Address = ""
		result.Observer = ""
		result.ValidUntil = 0
	}
	return result
}

// ObservationSnapshot returns only the current native owner's in-memory facts.
func (s *Service) ObservationSnapshot() lighthouse.AddressObservation {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.scope == nil || s.scope.ctx.Err() != nil || s.scope.observation == nil {
		return lighthouse.AddressObservation{State: "unknown"}
	}
	return s.scope.observation.snapshot()
}
