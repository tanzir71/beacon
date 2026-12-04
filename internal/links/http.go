package links

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/links/policy"
)

const httpProtocol protocol.ID = "/beacon/http/1.1"

func peerHTTPOperation() time.Duration {
	return time.Duration(policy.Internet().OperationMillis) * time.Millisecond
}

func (s *Service) prepareHTTP(r *serviceScope) {
	if s.opts.ServePeerHTTP == nil {
		return
	}
	r.h.SetStreamHandler(httpProtocol, s.peerHTTPHandler(r))
}

func (s *Service) peerHTTPHandler(r *serviceScope) network.StreamHandler {
	return func(stream network.Stream) {
		if !r.gater.privateReceptionAllowed(stream.Conn().RemotePeer(), stream.Conn().RemoteMultiaddr(), stream.Conn().LocalMultiaddr()) || !r.admit() {
			_ = stream.Reset()
			return
		}
		defer r.release()
		defer func() { _ = stream.Close() }()
		ctx, cancel := context.WithTimeout(r.ctx, time.Duration(policy.SiteHTTP().LifetimeMillis)*time.Millisecond)
		defer cancel()
		ctx, cancelPrivate := r.gater.privateOperation(ctx, stream.Conn())
		defer cancelPrivate()
		headerTimer := time.AfterFunc(peerHTTPOperation(), cancel)
		defer headerTimer.Stop()
		stop := watchStream(ctx, stream)
		defer stop()
		if err := stream.SetDeadline(time.Now().Add(peerHTTPOperation())); err != nil {
			_ = stream.Reset()
			return
		}
		memory := policy.PeerHTTP().HeaderBytes + policy.PeerHTTP().RequestBytes + policy.PeerHTTP().ResponseBytes
		if stream.Scope().ReserveMemory(memory, network.ReservationPriorityAlways) != nil {
			_ = stream.Reset()
			return
		}
		defer stream.Scope().ReleaseMemory(memory)
		secured, err := r.remember(stream.Conn())
		if err != nil {
			_ = stream.Reset()
			return
		}
		var fileBytes int64
		var fileTimer *time.Timer
		defer func() {
			if fileTimer != nil {
				fileTimer.Stop()
			}
		}()
		conn := &siteHTTPConn{Stream: stream, ctx: ctx, allowed: func() bool {
			return r.gater.privateReceptionAllowed(stream.Conn().RemotePeer(), stream.Conn().RemoteMultiaddr(), stream.Conn().LocalMultiaddr())
		}, beginTransfer: func() (func(), error) {
			if fileBytes > 0 {
				return r.gater.beginSiteTransfer(ctx, stream.Conn(), fileBytes)
			}
			return r.gater.beginSiteTransfer(ctx, stream.Conn())
		}}
		defer conn.releaseTransfer()
		request, reader, err := peerhttp.ReadStreamRequest(conn)
		if err != nil {
			_ = stream.Reset()
			return
		}
		request = request.WithContext(ctx)
		request.RemoteAddr = "peer:" + secured
		startTransfer := func() error {
			if !headerTimer.Stop() || ctx.Err() != nil {
				return ErrPeerUnavailable
			}
			return conn.enable()
		}
		response := peerhttp.NewNativeResponse(conn, request, reader, startTransfer, func(size int64) error {
			fileBytes = size
			fileTimer = time.AfterFunc(time.Duration(policy.FileTransfers().LifetimeMillis)*time.Millisecond, cancel)
			return startTransfer()
		})
		defer response.Close()
		served := s.callPeerHTTP(ctx, secured, response, request)
		if !served && !response.Rejected() || ctx.Err() != nil || !r.gater.privateReceptionAllowed(stream.Conn().RemotePeer(), stream.Conn().RemoteMultiaddr(), stream.Conn().LocalMultiaddr()) {
			_ = stream.Reset()
			return
		}
		if response.Owner != nil {
			stopOwner := watchStream(response.Owner, stream)
			defer stopOwner()
		}
		if response.WriteTo(stream, request) != nil {
			_ = stream.Reset()
			return
		}
		if conn.idle.Load() {
			// A successful SDK Write may still own buffered native output. Keep
			// the grant and finite source allowance until the reader closes its
			// response, rather than returning the queued tail to idle shaping.
			if stream.CloseWrite() == nil {
				_, _ = reader.ReadByte()
			}
		}
	}
}

func (s *Service) callPeerHTTP(ctx context.Context, secured string, w http.ResponseWriter, request *http.Request) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	s.opts.ServePeerHTTP(ctx, secured, w, request)
	return true
}

// RoundTripPeerHTTP opens one HTTP stream on an already admitted private
// connection. It neither dials nor turns a mailbox-only grant into site access.
// The complete bounded response is read before the invocation lease is released.
func (s *Service) RoundTripPeerHTTP(ctx context.Context, family, public string, request *http.Request) (*http.Response, error) {
	if family != "beacon" && family != "internet" {
		return nil, ErrRejected
	}
	return s.roundTripPeerHTTP(ctx, family, public, request, false)
}

// RoundTripSiteHTTP selects the quickest admitted connection by protocol response
// time, then reuses that current choice for at most one minute. No HTTP request
// body is sent during selection. Only body-free GET/HEAD can fall back after an
// ambiguous exchange; a form mutation or upgrade is never replayed. Only gateway
// requests bearing the private SiteContext return streaming bodies: callers
// must close them. Control responses remain completely buffered and bounded.
func (s *Service) RoundTripSiteHTTP(ctx context.Context, public string, request *http.Request) (*http.Response, error) {
	return s.roundTripPeerHTTP(ctx, "", public, request, true)
}

func (s *Service) roundTripPeerHTTP(ctx context.Context, family, public string, request *http.Request, automatic bool) (*http.Response, error) {
	if request == nil || request.URL == nil || !peerhttp.ValidPath(request.URL.Path) || len(request.URL.RawQuery) > 4096 || len(request.Method) > 16 || request.Method == "CONNECT" || request.Method == "TRACE" || peerhttp.WorkerRequest(request.Header) || request.ContentLength > int64(policy.PeerHTTP().RequestBytes) {
		return nil, ErrRejected
	}
	if request.Header.Get("Upgrade") != "" && (!automatic || !peerhttp.IsSiteContext(request.Context()) || !peerhttp.WebSocketRequest(request)) {
		return nil, ErrRejected
	}
	_, file := peerhttp.FileResponseLimit(request.Context())
	if file && (request.Method != http.MethodGet && request.Method != http.MethodHead || request.Body != nil && request.Body != http.NoBody || request.ContentLength != 0 || request.Header.Get("Upgrade") != "") {
		return nil, ErrRejected
	}
	if automatic && (peerhttp.IsSiteContext(request.Context()) || file) {
		return s.roundTripSiteStream(ctx, public, request)
	}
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
	defer r.release()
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
	limit := peerHTTPOperation()
	if automatic {
		limit *= 2 // One failed exchange plus bounded fallback; each stays at 2s.
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	stopRun := context.AfterFunc(r.ctx, cancel)
	defer stopRun()
	attempted := make(map[string]bool)
	for range maxHTTPPathCandidates {
		op, cancelAttempt := context.WithTimeout(ctx, peerHTTPOperation())
		var stream network.Stream
		if automatic {
			stream, err = r.openSiteHTTP(op, id, attempted)
		} else {
			stream, err = r.openPeerProtocol(op, id, family, httpProtocol)
		}
		if err != nil {
			cancelAttempt()
			return nil, err
		}
		attempted[stream.Conn().ID()] = true
		response, exchangeErr := r.exchangePeerHTTP(op, stream, id, public, request)
		cancelAttempt()
		if exchangeErr == nil {
			return response, nil
		}
		r.forgetHTTPPath(id, stream.Conn().ID())
		err = exchangeErr
		if !automatic || request.Method != http.MethodGet && request.Method != http.MethodHead || request.Body != nil && request.Body != http.NoBody || request.ContentLength != 0 || ctx.Err() != nil {
			return nil, err
		}
	}
	return nil, err
}

func (r *serviceScope) exchangePeerHTTP(ctx context.Context, stream network.Stream, id peer.ID, public string, request *http.Request) (*http.Response, error) {
	defer func() { _ = stream.Close() }()
	ctx, cancelPrivate := r.gater.privateOperation(ctx, stream.Conn())
	defer cancelPrivate()
	stop := watchStream(ctx, stream)
	defer stop()
	if err := stream.SetDeadline(time.Now().Add(peerHTTPOperation())); err != nil {
		_ = stream.Reset()
		return nil, err
	}
	key, err := transportNostrKey(stream.Conn().RemotePublicKey())
	if err != nil || key != public || stream.Conn().RemotePeer() != id || !r.gater.privateConnectionAllowed(id, stream.Conn().RemoteMultiaddr(), stream.Conn().LocalMultiaddr()) {
		_ = stream.Reset()
		return nil, ErrPeerUnavailable
	}
	memory := policy.PeerHTTP().HeaderBytes + policy.PeerHTTP().ResponseBytes
	if stream.Scope().ReserveMemory(memory, network.ReservationPriorityAlways) != nil {
		return nil, ErrBusy
	}
	defer stream.Scope().ReleaseMemory(memory)
	outgoing, err := writePeerHTTPRequest(ctx, stream, public, request)
	if err != nil {
		_ = stream.Reset()
		return nil, err
	}
	response, err := peerhttp.ReadResponse(stream, outgoing)
	if err != nil {
		_ = stream.Reset()
		return nil, err
	}
	if ctx.Err() != nil || !r.gater.privateConnectionAllowed(id, stream.Conn().RemoteMultiaddr(), stream.Conn().LocalMultiaddr()) {
		return nil, ErrPeerUnavailable
	}
	if _, err := r.remember(stream.Conn()); err != nil {
		return nil, err
	}
	return response, nil
}

func writePeerHTTPRequest(ctx context.Context, stream network.Stream, public string, request *http.Request) (*http.Request, error) {
	outgoing := request.Clone(ctx)
	outgoing.Header = request.Header.Clone()
	peerhttp.StripRequest(outgoing.Header)
	outgoing.URL.Scheme, outgoing.URL.Host, outgoing.URL.User = "", "", nil
	outgoing.URL.Opaque = ""
	if outgoing.Host == "" {
		outgoing.Host = public
	}
	outgoing.RequestURI, outgoing.Close = "", !peerhttp.WebSocketRequest(outgoing)
	headerBytes := len(outgoing.Method) + len(outgoing.URL.RequestURI()) + len(outgoing.Host) + 128
	for key, values := range outgoing.Header {
		for _, value := range values {
			headerBytes += len(key) + len(value) + 4
			if headerBytes > policy.PeerHTTP().HeaderBytes || strings.ContainsAny(key+value, "\r\n") {
				_ = stream.Reset()
				return nil, ErrTooLarge
			}
		}
	}
	if headerBytes > policy.PeerHTTP().HeaderBytes || strings.ContainsAny(outgoing.Host, "\r\n") {
		_ = stream.Reset()
		return nil, ErrTooLarge
	}
	if outgoing.Body != nil {
		outgoing.Body = http.MaxBytesReader(nil, outgoing.Body, int64(policy.PeerHTTP().RequestBytes))
	}
	if err := outgoing.Write(stream); err != nil {
		_ = stream.Reset()
		return nil, err
	}
	return outgoing, nil
}
