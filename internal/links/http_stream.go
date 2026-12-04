package links

import (
	"context"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/links/policy"
)

type peerHTTPAddress string

func (a peerHTTPAddress) Network() string { return "libp2p" }
func (a peerHTTPAddress) String() string  { return string(a) }

// siteHTTPConn keeps the existing stream/source admission owner. Enabling a
// granted site replaces only the short header deadline with finite idle and
// lifetime bounds; every I/O still checks the live native source policy.
type siteHTTPConn struct {
	network.Stream
	ctx            context.Context
	allowed        func() bool
	idle           atomic.Bool
	onClose        func()
	once           sync.Once
	transferMu     sync.Mutex
	beginTransfer  func() (func(), error)
	finishTransfer func()
	closed         bool
}

func (c *siteHTTPConn) LocalAddr() net.Addr  { return peerHTTPAddress(c.Conn().LocalPeer().String()) }
func (c *siteHTTPConn) RemoteAddr() net.Addr { return peerHTTPAddress(c.Conn().RemotePeer().String()) }
func (c *siteHTTPConn) deadline() time.Time {
	until := time.Now().Add(time.Duration(policy.SiteHTTP().IdleMillis) * time.Millisecond)
	if end, ok := c.ctx.Deadline(); ok && end.Before(until) {
		until = end
	}
	return until
}
func (c *siteHTTPConn) enable() error {
	if err := c.startTransfer(); err != nil {
		return err
	}
	c.idle.Store(true)
	return c.SetDeadline(c.deadline())
}

func (c *siteHTTPConn) startTransfer() error {
	c.transferMu.Lock()
	defer c.transferMu.Unlock()
	if c.closed || c.ctx.Err() != nil {
		return ErrPeerUnavailable
	}
	if c.finishTransfer == nil && c.beginTransfer != nil {
		finish, err := c.beginTransfer()
		if err != nil {
			return err
		}
		c.finishTransfer = finish
	}
	return nil
}

func (c *siteHTTPConn) releaseTransfer() {
	c.transferMu.Lock()
	finish := c.finishTransfer
	c.finishTransfer = nil
	c.transferMu.Unlock()
	if finish != nil {
		finish()
	}
}
func (c *siteHTTPConn) Read(b []byte) (int, error) {
	if c.ctx.Err() != nil || c.allowed != nil && !c.allowed() {
		return 0, ErrPeerUnavailable
	}
	if c.idle.Load() {
		if err := c.SetReadDeadline(c.deadline()); err != nil {
			return 0, err
		}
	}
	return c.Stream.Read(b)
}
func (c *siteHTTPConn) Write(b []byte) (int, error) {
	if c.ctx.Err() != nil || c.allowed != nil && !c.allowed() {
		return 0, ErrPeerUnavailable
	}
	if c.idle.Load() {
		if err := c.SetWriteDeadline(c.deadline()); err != nil {
			return 0, err
		}
	}
	return c.Stream.Write(b)
}
func (c *siteHTTPConn) Close() error {
	var err error
	c.once.Do(func() {
		c.transferMu.Lock()
		c.closed = true
		c.transferMu.Unlock()
		err = c.Stream.Reset()
		c.releaseTransfer()
		if c.onClose != nil {
			c.onClose()
		}
	})
	return err
}

func (s *Service) roundTripSiteStream(ctx context.Context, public string, request *http.Request) (*http.Response, error) {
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
	lifetime := policy.SiteHTTP().LifetimeMillis
	if limit, file := peerhttp.FileResponseLimit(request.Context()); file {
		lifetime = policy.FileTransfers().LifetimeMillis
		ctx = peerhttp.FileContext(ctx, limit) // Preserve the ceiling through request.Clone.
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(lifetime)*time.Millisecond)
	stopRun := context.AfterFunc(r.ctx, cancel)
	cleanup := sync.OnceFunc(func() { stopRun(); cancel(); r.release() })
	handed := false
	defer func() {
		if !handed {
			cleanup()
		}
	}()
	r.mu.Lock()
	known, ok := r.peers[public]
	r.mu.Unlock()
	if !ok {
		return nil, ErrPeerUnavailable
	}
	id, err := peer.Decode(known.PeerID)
	if err != nil {
		return nil, err
	}
	opening, cancelOpening := context.WithTimeout(ctx, 2*peerHTTPOperation())
	defer cancelOpening()
	attempted := make(map[string]bool)
	for range maxHTTPPathCandidates {
		op, cancelAttempt := context.WithTimeout(opening, peerHTTPOperation())
		stream, openErr := r.openSiteHTTP(op, id, attempted)
		cancelAttempt()
		if openErr != nil {
			return nil, openErr
		}
		attempted[stream.Conn().ID()] = true
		headersUntil := time.Now().Add(peerHTTPOperation())
		if end, ok := opening.Deadline(); ok && end.Before(headersUntil) {
			headersUntil = end
		}
		response, exchangeErr := r.exchangeSiteStream(ctx, stream, id, public, request, headersUntil, cleanup)
		if exchangeErr == nil {
			handed = true
			return response, nil
		}
		r.forgetHTTPPath(id, stream.Conn().ID())
		err = exchangeErr
		// Upgrades and mutations are never retried after an ambiguous exchange.
		if peerhttp.WebSocketRequest(request) || request.Method != http.MethodGet && request.Method != http.MethodHead || request.Body != nil && request.Body != http.NoBody || request.ContentLength != 0 || opening.Err() != nil {
			return nil, err
		}
	}
	return nil, err
}

func (r *serviceScope) exchangeSiteStream(ctx context.Context, stream network.Stream, id peer.ID, public string, request *http.Request, headersUntil time.Time, cleanup func()) (*http.Response, error) {
	ctx, cancelPrivate := r.gater.privateOperation(ctx, stream.Conn())
	success := false
	defer func() {
		if !success {
			cancelPrivate()
		}
	}()
	key, err := transportNostrKey(stream.Conn().RemotePublicKey())
	if err != nil || key != public || stream.Conn().RemotePeer() != id || !r.gater.privateConnectionAllowed(id, stream.Conn().RemoteMultiaddr(), stream.Conn().LocalMultiaddr()) {
		_ = stream.Reset()
		return nil, ErrPeerUnavailable
	}
	memory := policy.PeerHTTP().HeaderBytes + policy.PeerHTTP().RequestBytes + 2*policy.SiteHTTP().BufferBytes
	if stream.Scope().ReserveMemory(memory, network.ReservationPriorityAlways) != nil {
		_ = stream.Reset()
		return nil, ErrBusy
	}
	stop := watchStream(ctx, stream)
	conn := &siteHTTPConn{Stream: stream, ctx: ctx, allowed: func() bool {
		return r.gater.privateConnectionAllowed(id, stream.Conn().RemoteMultiaddr(), stream.Conn().LocalMultiaddr())
	}, beginTransfer: func() (func(), error) {
		if limit, file := peerhttp.FileResponseLimit(request.Context()); file {
			return r.gater.beginSiteTransfer(ctx, stream.Conn(), limit)
		}
		return r.gater.beginSiteTransfer(ctx, stream.Conn())
	}}
	defer func() {
		if !success {
			_ = stream.Reset()
			conn.releaseTransfer()
			stop()
			stream.Scope().ReleaseMemory(memory)
		}
	}()
	if err := stream.SetDeadline(headersUntil); err != nil {
		return nil, err
	}
	// A local gateway action may fund its exact admitted source before request/
	// response headers. This does not extend the original header deadline.
	if err := conn.startTransfer(); err != nil {
		return nil, err
	}
	outgoing, err := writePeerHTTPRequest(ctx, stream, public, request)
	if err != nil {
		return nil, err
	}
	response, err := peerhttp.ReadSiteResponse(conn, outgoing)
	if err != nil {
		return nil, err
	}
	if ctx.Err() != nil || !r.gater.privateConnectionAllowed(id, stream.Conn().RemoteMultiaddr(), stream.Conn().LocalMultiaddr()) {
		return nil, ErrPeerUnavailable
	}
	if _, err := r.remember(stream.Conn()); err != nil {
		return nil, err
	}
	if err := conn.enable(); err != nil {
		return nil, err
	}
	done := make(chan struct{})
	conn.onClose = func() {
		close(done)
		cancelPrivate()
		stop()
		stream.Scope().ReleaseMemory(memory)
		cleanup()
	}
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-done:
		}
	}()
	success = true
	return response, nil
}
