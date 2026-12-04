package links

import (
	"context"
	"net/netip"
	"sync"
	"sync/atomic"

	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/policy"
)

type peerSocketKey struct {
	endpoint netip.AddrPort
	protocol int
}

type peerSocketSource struct {
	ctx           context.Context
	cancel        context.CancelFunc
	restricted    bool
	attempt       *reachDialAttempt
	pending       *nativeDialRoute
	ingress       *incomingAuthorization
	personal      atomic.Pointer[incomingAuthorization]
	bootstrap     *nativeObservationBootstrap
	publicControl bool
	callback      *observationCallback
	remoteIP      netip.Addr
	localIP       netip.Addr
	native        atomic.Pointer[nativeConnection]
	siteTraffic   nativeSiteTraffic
}

type peerDialSession struct {
	g           *lanGater
	id          peer.ID
	key         peerSocketKey
	address     ma.Multiaddr
	lease       *dialAuthorization
	dialCtx     context.Context
	ctx         context.Context
	cancelRoot  context.CancelFunc
	source      atomic.Pointer[peerSocketSource]
	established atomic.Bool
	attempt     reachDialAttempt
	authMu      sync.Mutex
	authErr     error
	startup     func()
	releaseOnce sync.Once
	pending     *nativeDialRoute
	bootstrap   *nativeObservationBootstrap
}

type peerDialKey struct{}

func (g *lanGater) registerPeerDial(ctx context.Context, id peer.ID, address ma.Multiaddr, lease *dialAuthorization) (*peerDialSession, error) {
	endpoint, protocol, valid := policy.DirectEndpoint(address)
	if !valid || !g.introducedRoute(lease.proof, address) || g.permits(address) && !restrictedRole(lease.proof) || lease.receipt == nil || (lease.proof.Source != dialSignedRecord && lease.proof.Source != dialApprovedSeed) {
		return nil, ErrNoIntroduction
	}
	lifetime := g.lifetime
	if lifetime == nil {
		lifetime = lease.ctx
	}
	owned, cancel := context.WithCancel(lifetime)
	session := &peerDialSession{g: g, id: id, key: peerSocketKey{endpoint, protocol}, address: address, lease: lease,
		dialCtx: ctx, ctx: owned, cancelRoot: cancel}
	if !g.permits(address) {
		session.pending = g.bindNativeDial(owned, lease.proof.PublicKey, address)
		if session.pending == nil {
			session.bindObservationBootstrap()
		}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.outgoing == nil {
		g.outgoing = make(map[peerSocketKey]*peerDialSession)
	}
	if g.outgoing[session.key] != nil || len(g.outgoing) >= MaxConnections+maxRequests {
		session.pending.close()
		session.bootstrap.close()
		cancel()
		return nil, ErrBusy
	}
	g.outgoing[session.key] = session
	return session, nil
}

// The maintained transport has already acquired its connection/peer scope when
// this is called by the raw TCP dialer or the first QUIC packet write.
func (s *peerDialSession) authorize(ctx context.Context) (*peerSocketSource, error) {
	if err := s.check(); err != nil {
		return nil, err
	}
	if source := s.source.Load(); source != nil {
		return source, nil
	}
	s.authMu.Lock()
	defer s.authMu.Unlock()
	if s.authErr != nil {
		return nil, s.authErr
	}
	if source := s.source.Load(); source != nil {
		return source, s.check()
	}
	finish, ok := s.g.traffic.BeginHandshake()
	if !ok {
		s.authErr = ErrBusy
		return nil, s.authErr
	}
	s.startup = finish
	lease, cancel, err := s.lease.receipt.AuthorizeWANAddressFor(ctx, s.ctx, s.address.String(), s.g.sourceNow())
	if err != nil {
		s.authErr = err
		finish()
		s.startup = nil
		return nil, err
	}
	source := &peerSocketSource{ctx: lease, cancel: cancel, restricted: restrictedRole(s.lease.proof), attempt: &s.attempt, pending: s.pending, bootstrap: s.bootstrap}
	s.source.Store(source)
	return source, s.check()
}

func (s *peerDialSession) check() error {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	if source := s.source.Load(); source != nil && source.native.Load() != nil {
		if source.ctx.Err() != nil {
			return source.ctx.Err()
		}
		if !s.g.nativeTransportAllowed(source) {
			return ErrDialPolicy
		}
		return nil
	}
	if s.pending != nil {
		if !s.g.nativeDialCurrent(s.pending) {
			return ErrDialPolicy
		}
		if source := s.source.Load(); source != nil {
			return source.ctx.Err()
		}
		return nil
	}
	if s.bootstrap != nil {
		if s.bootstrap.ctx.Err() != nil || s.bootstrap.epoch.Err() != nil || !(s.g.ordinaryLANAllowed() || s.g.mailboxAllowed() || s.g.ordinaryWANAllowed()) {
			return ErrDialPolicy
		}
		if source := s.source.Load(); source != nil {
			return source.ctx.Err()
		}
		return nil
	}
	if !s.g.introducedRoute(s.lease.proof, s.address) {
		return ErrDialPolicy
	}
	if source := s.source.Load(); source != nil {
		return source.ctx.Err()
	}
	return nil
}

func (s *peerDialSession) finishStartup() {
	s.authMu.Lock()
	defer s.authMu.Unlock()
	if s.startup != nil {
		s.startup()
		s.startup = nil
	}
}

func (s *peerDialSession) cancel() {
	s.cancelRoot()
	if source := s.source.Load(); source != nil {
		source.cancel()
	}
}

// Release only after the native dial/connection has actually retired. Leaving
// the cancelled endpoint registered prevents stale queued packets borrowing a
// replacement source lease for the same socket address.
func (s *peerDialSession) release() {
	s.releaseOnce.Do(func() {
		s.pending.close()
		s.bootstrap.close()
		s.cancel()
		s.finishStartup()
		s.g.mu.Lock()
		if s.g.outgoing[s.key] == s {
			delete(s.g.outgoing, s.key)
		}
		s.g.mu.Unlock()
	})
}

func (g *lanGater) outgoingSession(address ma.Multiaddr) *peerDialSession {
	endpoint, protocol, valid := policy.DirectEndpoint(address)
	if !valid {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.outgoing[peerSocketKey{endpoint, protocol}]
}

func (g *lanGater) connectionAllowed(id peer.ID, address ma.Multiaddr, local ...ma.Multiaddr) bool {
	if _, _, circuit := policy.CircuitEndpoint(address); circuit {
		owner := g.relayClient.Load()
		return g.permitsRoute(address) && owner != nil && owner.circuit(id, address) != nil
	}
	if g.permits(address) {
		return g.ordinaryLANAllowed() || g.restrictedConnectionContext(id, address) != nil || g.mailboxAllowed() && g.publicMailbox()
	}
	if source := g.establishedNativeSource(address, local...); source != nil && source.publicControl && source.personal.Load() != nil {
		return source.native.Load().id == id && g.nativeTransportAllowed(source)
	}
	if session := g.outgoingSession(address); session != nil && session.id == id && session.source.Load() != nil && (session.source.Load().native.Load() != nil || session.pending != nil || session.bootstrap != nil) {
		return session.check() == nil
	}
	if !g.permitsWAN(address) && g.incomingPeer(id, address) == nil && g.restrictedConnectionContext(id, address) == nil && g.observationIncoming(id, address) == nil && !g.publicWANAllowed() {
		return false
	}
	if session := g.outgoingSession(address); session != nil && session.id == id && session.source.Load() != nil && session.check() == nil {
		return true
	}
	return g.incomingConnectionContext(id, address) != nil && (len(local) == 0 || len(local) == 1 && g.incomingLocalAllowed(id, address, local[0]))
}
