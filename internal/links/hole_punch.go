package links

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/p2p/protocol/holepunch"
	"github.com/libp2p/go-libp2p/p2p/protocol/identify"
	ma "github.com/multiformats/go-multiaddr"
	manet "github.com/multiformats/go-multiaddr/net"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
	"github.com/tanzir71/beacon/internal/links/policy"
)

type holePunchStore interface {
	relaySourceStore
	RecordSource
}

type holePunchScope struct {
	s         *Service
	r         *serviceScope
	store     holePunchStore
	sdk       *holepunch.Service
	ids       identify.IDService
	ready     atomic.Bool
	mu        sync.Mutex
	closed    bool
	attempts  map[peer.ID]*holePunchAttempt
	next      map[peer.ID]time.Time
	streams   map[*holePunchStream]struct{}
	started   uint64
	succeeded uint64
	refused   uint64
}

type holePunchAttempt struct {
	owner              *holePunchScope
	conn               network.Conn
	ctx                context.Context
	cancel             context.CancelFunc
	stopCircuit        func() bool
	cancelRecord       context.CancelFunc
	finishIntroduction func()
	revoke             func()
	wire               []byte
	info               peer.AddrInfo
	proof              dialProvenance
	routes             []*nativeDialRoute
	stopRoutes         []func() bool
	receipt            *addressbook.DialReservation
	ready              atomic.Bool
	dialed             atomic.Bool
	once               sync.Once
}

type holePunchAttemptKey struct{}

func (s *Service) prepareHolePunch(r *serviceScope) error {
	store, ok := s.opts.Records.(holePunchStore)
	if !ok || r.relayClient == nil || s.opts.AllowWAN == nil {
		return nil
	}
	identified, ok := r.h.(interface{ IDService() identify.IDService })
	if !ok {
		return ErrNoIntroduction
	}
	owner := &holePunchScope{s: s, r: r, store: store, ids: identified.IDService(),
		attempts: make(map[peer.ID]*holePunchAttempt), next: make(map[peer.ID]time.Time), streams: make(map[*holePunchStream]struct{})}
	adapter := &holePunchHost{Host: r.h, owner: owner}
	sdk, err := holepunch.NewService(adapter, owner.ids, owner.localAddresses, holepunch.WithAddrFilter(owner), holepunch.DirectDialTimeout(connectionDialTimeout), holepunch.WithTracer(owner))
	if err != nil {
		return err
	}
	owner.sdk = sdk
	r.holePunch = owner
	return nil
}

func (p *holePunchScope) allowed() bool {
	return p.r.ctx.Err() == nil && (p.r.gater.ordinaryLANAllowed() || p.r.gater.ordinaryWANAllowed())
}

func (p *holePunchScope) parentAllowed(conn network.Conn) bool {
	return conn != nil && p.allowed() && conn.Stat().Limited && !conn.IsClosed() &&
		p.r.gater.connectionAllowed(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr()) &&
		p.r.gater.privateConnectionAllowed(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr()) &&
		p.r.gater.privateReceptionAllowed(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr())
}

func (p *holePunchScope) directAddresses(proof dialProvenance, offered []ma.Multiaddr) []ma.Multiaddr {
	var result []ma.Multiaddr
	for _, address := range offered {
		if _, _, direct := policy.DirectEndpoint(address); !direct || !p.r.gater.introducedRoute(proof, address) {
			continue
		}
		_, beacon := p.r.gater.nativeBeaconProof(proof.PublicKey, address, time.Now())
		if manet.IsPublicAddr(address) || p.s.holePunchPrivateForTest || beacon && p.r.gater.ordinaryLANAllowed() {
			result = append(result, address)
		}
	}
	return result
}

// Every address we send is part of this node's current signed self publication.
// A source-owned observed NAT endpoint need not have passed an inbound probe:
// advertising it does not claim direct reachability.
func (p *holePunchScope) localAddresses() []ma.Multiaddr {
	if !p.allowed() || p.r.exchange == nil {
		return nil
	}
	wire, _ := p.r.exchange.current()
	info, _, _, err := recordIntroduction(wire, time.Now())
	if err != nil || info.ID != p.r.localID {
		return nil
	}
	var result []ma.Multiaddr
	var live []ma.Multiaddr
	var beaconCandidates []ma.Multiaddr
	if p.r.gater.ordinaryLANAllowed() && p.r.observation != nil {
		beaconCandidates = p.r.observation.publicationCandidates()
	}
	for _, text := range p.s.Addresses() {
		if address, err := ma.NewMultiaddr(text); err == nil {
			endpoint, _ := ma.SplitLast(address)
			live = append(live, endpoint)
		}
	}
	for _, address := range info.Addrs {
		beacon := slices.ContainsFunc(beaconCandidates, func(candidate ma.Multiaddr) bool { return candidate.Equal(address) })
		if _, _, direct := policy.DirectEndpoint(address); direct && (manet.IsPublicAddr(address) || p.s.holePunchPrivateForTest || beacon) {
			result = append(result, address)
		}
	}
	return intersectPunchAddresses(result, live)
}

func (p *holePunchScope) current(id peer.ID) *holePunchAttempt {
	p.mu.Lock()
	defer p.mu.Unlock()
	attempt := p.attempts[id]
	if attempt == nil || !attempt.ready.Load() || attempt.ctx.Err() != nil || !p.parentAllowed(attempt.conn) {
		return nil
	}
	return attempt
}

func (p *holePunchScope) begin(conn network.Conn) (*holePunchAttempt, error) {
	if !p.parentAllowed(conn) || len(p.localAddresses()) == 0 {
		return nil, ErrNoIntroduction
	}
	circuit := p.r.relayClient.circuit(conn.RemotePeer(), conn.RemoteMultiaddr())
	if circuit == nil || !p.s.exchangeBudget.request(conn.RemotePeer(), time.Now()) || !p.r.admit() {
		return nil, ErrNoIntroduction
	}
	ctx, cancel := context.WithTimeout(p.r.ctx, requestTimeout)
	attempt := &holePunchAttempt{owner: p, conn: conn, ctx: ctx, cancel: cancel}
	attempt.stopCircuit = context.AfterFunc(circuit.ctx, cancel)
	p.mu.Lock()
	if p.closed || p.attempts[conn.RemotePeer()] != nil || time.Now().Before(p.next[conn.RemotePeer()]) || len(p.attempts) >= maxRequests {
		p.refused++
		p.mu.Unlock()
		attempt.stopCircuit()
		cancel()
		p.r.release()
		return nil, ErrBusy
	}
	p.attempts[conn.RemotePeer()] = attempt
	p.mu.Unlock()
	failed := true
	defer func() {
		if failed {
			p.mu.Lock()
			p.refused++
			p.mu.Unlock()
			attempt.finish()
		}
	}()
	public, err := transportNostrKey(conn.RemotePublicKey())
	if err != nil {
		return nil, err
	}
	wire, err := p.store.Record(ctx, public, time.Now())
	if err != nil {
		return nil, err
	}
	info, proof, _, err := recordIntroduction(wire, time.Now())
	if err != nil || info.ID != conn.RemotePeer() {
		return nil, ErrNoIntroduction
	}
	direct := peer.AddrInfo{ID: info.ID, Addrs: p.directAddresses(proof, info.Addrs)}
	if len(direct.Addrs) == 0 {
		return nil, ErrNoIntroduction
	}
	for _, address := range direct.Addrs {
		if route := p.r.gater.bindNativeDial(ctx, proof.PublicKey, address); route != nil {
			attempt.routes = append(attempt.routes, route)
			attempt.stopRoutes = append(attempt.stopRoutes, context.AfterFunc(route.ctx, cancel))
		} else if !p.r.gater.ordinaryWANAllowed() && !p.r.gater.permits(address) {
			return nil, ErrNoIntroduction // A later curator epoch cannot rescue setup.
		}
	}
	record, cancelRecord, err := p.store.AuthorizePeerRecordFor(ctx, p.r.ctx, wire, time.Now())
	if err != nil {
		return nil, err
	}
	attempt.cancelRecord = cancelRecord
	stopRecord := context.AfterFunc(record, cancel)
	previousCancel := attempt.cancelRecord
	attempt.cancelRecord = func() { stopRecord(); previousCancel() }
	op, finish, err := p.r.beginIntroduction(ctx, info.ID, false)
	if err != nil {
		return nil, err
	}
	attempt.finishIntroduction = finish
	attempt.ctx = op
	op = context.WithValue(op, holePunchAttemptKey{}, attempt)
	receipt, err := p.store.ReserveDial(op, wire, time.Now())
	if err != nil {
		return nil, err
	}
	if receipt != nil {
		// Leave enough slack for the remote endpoint's independent retry jitter.
		// This is a later wake, never an earlier or additional retry grant.
		delay := time.Until(receipt.NextAttempt())
		if delay < time.Second {
			delay = time.Second
		}
		p.mu.Lock()
		p.next[info.ID] = time.Now().Add(delay * 3 / 2)
		p.mu.Unlock()
	}
	if receipt == nil || !receipt.Granted() {
		return nil, ErrNoIntroduction
	}
	revoke, err := p.r.gater.authorize(op, direct, dialSignedRecord, wire, receipt)
	if err != nil {
		return nil, err
	}
	attempt.wire, attempt.info, attempt.receipt, attempt.revoke = wire, direct, receipt, revoke
	attempt.proof = proof
	attempt.ready.Store(true)
	// Cancellation stops control I/O and dialing, but the SDK caller retains
	// this registration until it actually returns. A late SDK event cannot
	// finish a replacement attempt for the same peer. Handed-off connections
	// retain their own independently revocable signed source lifetime.
	failed = false
	return attempt, nil
}

func (a *holePunchAttempt) finish() {
	a.once.Do(func() {
		a.cancel()
		a.stopCircuit()
		for _, stop := range a.stopRoutes {
			stop()
		}
		for _, route := range a.routes {
			route.close()
		}
		if a.cancelRecord != nil {
			a.cancelRecord()
		}
		if a.revoke != nil {
			a.revoke()
		}
		if a.finishIntroduction != nil {
			a.finishIntroduction()
		}
		a.owner.mu.Lock()
		if a.owner.attempts[a.conn.RemotePeer()] == a {
			delete(a.owner.attempts, a.conn.RemotePeer())
		}
		a.owner.mu.Unlock()
		a.owner.r.release()
	})
}

func (p *holePunchScope) FilterLocal(id peer.ID, offered []ma.Multiaddr) []ma.Multiaddr {
	if p.current(id) == nil {
		return nil
	}
	return intersectPunchAddresses(offered, p.localAddresses())
}

func (p *holePunchScope) FilterRemote(id peer.ID, offered []ma.Multiaddr) []ma.Multiaddr {
	attempt := p.current(id)
	if attempt == nil || attempt.dialed.Load() {
		return nil
	}
	return attempt.directAddresses(intersectPunchAddresses(offered, attempt.info.Addrs))
}

func (a *holePunchAttempt) directAddresses(offered []ma.Multiaddr) []ma.Multiaddr {
	addresses := a.owner.directAddresses(a.proof, offered)
	return slices.DeleteFunc(addresses, func(address ma.Multiaddr) bool {
		for _, route := range a.routes {
			if route.address.Equal(address) && !a.owner.r.gater.nativeDialCurrent(route) {
				return true
			}
		}
		return false
	})
}

func intersectPunchAddresses(offered, signed []ma.Multiaddr) []ma.Multiaddr {
	var result []ma.Multiaddr
	for _, current := range signed {
		for _, remote := range offered {
			if remote.Equal(current) {
				result = append(result, current)
				break
			}
		}
	}
	return result
}

func (p *holePunchScope) start() {
	p.r.wg.Add(1)
	go func() {
		defer p.r.wg.Done()
		defer func() {
			if recover() != nil && p.r.ctx.Err() == nil {
				select {
				case p.r.failures <- i18n.Errorf("lighthouse.errorWorker"):
				default:
				}
			}
		}()
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-p.r.ctx.Done():
				return
			case now := <-tick.C:
				if !p.ready.Load() || !p.allowed() {
					continue
				}
				connections := p.r.h.Network().Conns()
				live := make(map[peer.ID]bool, len(connections))
				for _, conn := range connections {
					live[conn.RemotePeer()] = true
				}
				p.mu.Lock()
				for id := range p.next {
					if !live[id] {
						delete(p.next, id)
					}
				}
				p.mu.Unlock()
				for _, conn := range connections {
					if conn.IsClosed() || !conn.Stat().Limited || conn.Stat().Direction != network.DirInbound || hasDirectPeerConnection(p.r.h, conn.RemotePeer()) {
						continue
					}
					p.mu.Lock()
					when, known := p.next[conn.RemotePeer()]
					if !known {
						delay := time.Duration(policy.LAN().RetrySeconds[0]*(100+int64(policy.LAN().RetryJitterPercent))/100)*time.Second + time.Millisecond
						if p.s.holePunchImmediateForTest {
							delay = 0
						}
						when = now.Add(delay)
						p.next[conn.RemotePeer()] = when
					}
					busy := p.attempts[conn.RemotePeer()] != nil
					p.mu.Unlock()
					if now.Before(when) || busy {
						continue
					}
					attempt, err := p.begin(conn)
					if err != nil {
						p.mu.Lock()
						if !p.next[conn.RemotePeer()].After(now) {
							p.next[conn.RemotePeer()] = now.Add(time.Minute)
						}
						p.mu.Unlock()
						continue
					}
					select {
					case <-p.ids.IdentifyWait(conn):
						_ = p.sdk.DirectConnect(conn.RemotePeer())
					case <-attempt.ctx.Done():
					}
					attempt.finish()
					break // One existing peer per tick, no independent dial scan.
				}
			}
		}
	}()
}

func hasDirectPeerConnection(h host.Host, id peer.ID) bool {
	for _, conn := range h.Network().ConnsToPeer(id) {
		if !conn.IsClosed() && !conn.Stat().Limited {
			if _, _, valid := policy.DirectEndpoint(conn.RemoteMultiaddr()); valid {
				return true
			}
		}
	}
	return false
}

func (p *holePunchScope) Trace(event *holepunch.Event) {
	if event == nil {
		return
	}
	p.mu.Lock()
	attempt := p.attempts[event.Remote]
	if event.Type == holepunch.HolePunchAttemptEvtT {
		p.started++
	}
	if event.Type == holepunch.ProtocolErrorEvtT && attempt != nil {
		p.refused++
	}
	if result, ok := event.Evt.(*holepunch.EndHolePunchEvt); ok && event.Type == holepunch.EndHolePunchEvtT && result.Success {
		p.succeeded++
	}
	p.mu.Unlock()
	if attempt != nil && (event.Type == holepunch.ProtocolErrorEvtT || event.Type == holepunch.EndHolePunchEvtT) {
		attempt.cancel()
	}
}

func (p *holePunchScope) snapshot() lighthouse.ConnectionUpgradeSnapshot {
	p.mu.Lock()
	defer p.mu.Unlock()
	return lighthouse.ConnectionUpgradeSnapshot{Available: !p.closed && p.ready.Load(), Active: len(p.attempts), Attempts: p.started, Successful: p.succeeded, Refused: p.refused}
}

func (p *holePunchScope) close() {
	p.mu.Lock()
	p.closed = true
	for _, attempt := range p.attempts {
		attempt.cancel()
	}
	streams := make([]*holePunchStream, 0, len(p.streams))
	for stream := range p.streams {
		streams = append(streams, stream)
	}
	p.mu.Unlock()
	for _, stream := range streams {
		_ = stream.Stream.Reset()
		_ = stream.Reset()
	}
	_ = p.sdk.Close()
}
