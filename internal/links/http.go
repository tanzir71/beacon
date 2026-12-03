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

func (s *Service) prepareHTTP(r *serviceScope) {
	if s.opts.ServePeerHTTP == nil {
		return
	}
	r.h.SetStreamHandler(httpProtocol, func(stream network.Stream) {
		if !r.gater.privateReceptionAllowed(stream.Conn().RemotePeer(), stream.Conn().RemoteMultiaddr()) || !r.admit() {
			_ = stream.Reset()
			return
		}
		defer r.release()
		defer func() { _ = stream.Close() }()
		ctx, cancel := context.WithTimeout(r.ctx, requestTimeout)
		defer cancel()
		stop := watchStream(ctx, stream)
		defer stop()
		if err := stream.SetDeadline(time.Now().Add(requestTimeout)); err != nil {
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
		request, err := peerhttp.ReadRequest(stream)
		if err != nil {
			_ = stream.Reset()
			return
		}
		request = request.WithContext(ctx)
		request.RemoteAddr = "peer:" + secured
		response := peerhttp.NewResponse()
		if !s.callPeerHTTP(ctx, secured, response, request) || ctx.Err() != nil || !r.gater.privateReceptionAllowed(stream.Conn().RemotePeer(), stream.Conn().RemoteMultiaddr()) {
			_ = stream.Reset()
			return
		}
		if response.Owner != nil {
			stopOwner := watchStream(response.Owner, stream)
			defer stopOwner()
		}
		if response.WriteTo(stream, request) != nil {
			_ = stream.Reset()
		}
	})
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
	if family != "beacon" && family != "internet" || request == nil || request.URL == nil || !peerhttp.ValidPath(request.URL.Path) || len(request.URL.RawQuery) > 4096 || len(request.Method) > 16 || request.Method == "CONNECT" || request.Method == "TRACE" || peerhttp.WorkerRequest(request.Header) || request.ContentLength > int64(policy.PeerHTTP().RequestBytes) {
		return nil, ErrRejected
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
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	stopRun := context.AfterFunc(r.ctx, cancel)
	defer stopRun()
	stream, err := r.openPeerProtocol(ctx, id, family, httpProtocol)
	if err != nil {
		return nil, err
	}
	defer func() { _ = stream.Close() }()
	stop := watchStream(ctx, stream)
	defer stop()
	if err := stream.SetDeadline(time.Now().Add(requestTimeout)); err != nil {
		_ = stream.Reset()
		return nil, err
	}
	key, err := transportNostrKey(stream.Conn().RemotePublicKey())
	if err != nil || key != public || stream.Conn().RemotePeer() != id || !r.gater.privateConnectionAllowed(id, stream.Conn().RemoteMultiaddr()) {
		_ = stream.Reset()
		return nil, ErrPeerUnavailable
	}
	memory := policy.PeerHTTP().HeaderBytes + policy.PeerHTTP().ResponseBytes
	if stream.Scope().ReserveMemory(memory, network.ReservationPriorityAlways) != nil {
		return nil, ErrBusy
	}
	defer stream.Scope().ReleaseMemory(memory)
	outgoing := request.Clone(ctx)
	outgoing.Header = request.Header.Clone()
	peerhttp.Strip(outgoing.Header)
	outgoing.URL.Scheme, outgoing.URL.Host, outgoing.URL.User = "", "", nil
	outgoing.URL.Opaque = ""
	if outgoing.Host == "" {
		outgoing.Host = public
	}
	outgoing.RequestURI, outgoing.Close = "", true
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
	response, err := peerhttp.ReadResponse(stream, outgoing)
	if err != nil {
		_ = stream.Reset()
		return nil, err
	}
	if ctx.Err() != nil || !r.gater.privateConnectionAllowed(id, stream.Conn().RemoteMultiaddr()) {
		return nil, ErrPeerUnavailable
	}
	if _, err := r.remember(stream.Conn()); err != nil {
		return nil, err
	}
	return response, nil
}
