package links

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
	msmux "github.com/multiformats/go-multistream"
	"github.com/tanzir71/beacon/internal/links/policy"
)

// Four route classes, each with QUIC first and TCP fallback. Selection opens
// streams only on existing private connections; it never grants a dial.
const maxHTTPPathCandidates = 8
const httpPathFreshness = time.Minute

type httpPathChoice struct {
	connection, signature string
	expires               time.Time
}

type httpPath struct {
	conn            network.Conn
	rank, transport int
}

func (r *serviceScope) httpPathCandidates(id peer.ID, attempted map[string]bool) []httpPath {
	r.mu.Lock()
	failed := make(map[string]time.Time, len(r.httpFailures))
	for connection, until := range r.httpFailures {
		failed[connection] = until
	}
	r.mu.Unlock()
	now := time.Now()
	paths := make([]httpPath, 0, maxHTTPPathCandidates)
	for _, conn := range r.h.Network().ConnsToPeer(id) {
		// Label/measurement freshness is not source authority. A deliberate HTTP
		// exchange may renew stale evidence on this still-admitted secured socket.
		if attempted[conn.ID()] || now.Before(failed[conn.ID()]) || conn.IsClosed() || !r.gater.privateConnectionAllowed(id, conn.RemoteMultiaddr(), conn.LocalMultiaddr()) {
			continue
		}
		address := conn.RemoteMultiaddr()
		candidate := httpPath{conn: conn, rank: 1, transport: 1}
		if _, _, circuit := policy.CircuitEndpoint(address); circuit {
			candidate.rank = 3
		} else if r.gater.permits(address) {
			candidate.rank = 0
		} else if r.gater.connectionFamily(id, address, conn.LocalMultiaddr()) == "beacon" {
			candidate.rank = 2
		}
		if _, err := address.ValueForProtocol(ma.P_QUIC_V1); err == nil {
			candidate.transport = 0
		} else if _, err := address.ValueForProtocol(ma.P_TCP); err != nil {
			continue
		}
		paths = append(paths, candidate)
	}
	slices.SortFunc(paths, func(a, b httpPath) int {
		if a.rank != b.rank {
			return a.rank - b.rank
		}
		if a.transport != b.transport {
			return a.transport - b.transport
		}
		return strings.Compare(a.conn.ID(), b.conn.ID())
	})
	// Repeated sockets in one route/transport do not amplify comparison work.
	seen := make(map[[2]int]bool)
	bounded := paths[:0]
	for _, candidate := range paths {
		kind := [2]int{candidate.rank, candidate.transport}
		if !seen[kind] {
			bounded = append(bounded, candidate)
			seen[kind] = true
		}
	}
	return bounded
}

func httpPathSignature(paths []httpPath) string {
	var signature strings.Builder
	for _, path := range paths {
		signature.WriteString(strconv.Itoa(path.rank))
		signature.WriteByte(':')
		signature.WriteString(path.conn.ID())
		signature.WriteByte(';')
	}
	return signature.String()
}

func (r *serviceScope) rememberHTTPPath(id peer.ID, conn, signature string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ctx.Err() != nil {
		return
	}
	if r.httpPaths == nil {
		r.httpPaths = make(map[string]httpPathChoice)
	}
	now := time.Now()
	if len(r.httpPaths) >= r.gater.peerCapacity() {
		for key, choice := range r.httpPaths {
			if !now.Before(choice.expires) {
				delete(r.httpPaths, key)
			}
		}
		if _, exists := r.httpPaths[id.String()]; !exists && len(r.httpPaths) >= r.gater.peerCapacity() {
			return
		}
	}
	r.httpPaths[id.String()] = httpPathChoice{conn, signature, now.Add(httpPathFreshness)}
}

func (r *serviceScope) forgetHTTPPath(id peer.ID, connection string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.httpPaths[id.String()].connection == connection {
		delete(r.httpPaths, id.String())
	}
	if r.httpFailures == nil {
		r.httpFailures = make(map[string]time.Time)
	}
	now := time.Now()
	for key, until := range r.httpFailures {
		if !now.Before(until) {
			delete(r.httpFailures, key)
		}
	}
	if len(r.httpFailures) < r.gater.connectionCapacity()+maxRequests {
		r.httpFailures[connection] = now.Add(policy.RetryDelay(0))
	}
}

func (r *serviceScope) negotiateSiteHTTP(ctx context.Context, id peer.ID, path httpPath) (network.Stream, error) {
	if ctx.Err() != nil || path.conn.IsClosed() || !r.gater.privateConnectionAllowed(id, path.conn.RemoteMultiaddr(), path.conn.LocalMultiaddr()) {
		return nil, ErrPeerUnavailable
	}
	operation := ctx
	if path.conn.Stat().Limited {
		operation = network.WithAllowLimitedConn(ctx, "selected introduced HTTP circuit")
	}
	stream, err := path.conn.NewStream(operation)
	if err != nil {
		return nil, err
	}
	stop := watchStream(ctx, stream)
	selected, err := msmux.SelectOneOf([]string{string(httpProtocol)}, stream)
	if err == nil {
		err = stream.SetProtocol(httpProtocol)
	}
	stop()
	if err != nil || selected != string(httpProtocol) || ctx.Err() != nil || !r.gater.privateConnectionAllowed(id, path.conn.RemoteMultiaddr(), path.conn.LocalMultiaddr()) {
		_ = stream.ResetWithError(network.StreamProtocolNegotiationFailed)
		return nil, ErrPeerUnavailable
	}
	return stream, nil
}

func (r *serviceScope) openSiteHTTP(ctx context.Context, id peer.ID, attempted map[string]bool) (network.Stream, error) {
	paths := r.httpPathCandidates(id, attempted)
	if len(paths) == 0 {
		return nil, ErrPeerUnavailable
	}
	signature := httpPathSignature(paths)
	r.mu.Lock()
	choice := r.httpPaths[id.String()]
	r.mu.Unlock()
	if len(attempted) == 0 && choice.signature == signature && time.Now().Before(choice.expires) {
		for _, path := range paths {
			if path.conn.ID() == choice.connection {
				stream, err := r.negotiateSiteHTTP(ctx, id, path)
				if err == nil {
					return stream, nil
				}
				attempted[path.conn.ID()] = true
				r.forgetHTTPPath(id, path.conn.ID())
				break
			}
		}
	}
	if len(attempted) > 0 {
		// Once the fastest path fails, use the specified route/transport order.
		for _, path := range paths {
			if attempted[path.conn.ID()] {
				continue
			}
			stream, err := r.negotiateSiteHTTP(ctx, id, path)
			if err == nil {
				return stream, nil
			}
			attempted[path.conn.ID()] = true
		}
		return nil, ErrPeerUnavailable
	}
	// Compare protocol responses, not duplicate site requests. No form/body byte
	// is written until one winner remains and every losing stream has joined.
	type result struct {
		stream network.Stream
		err    error
	}
	racing, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan result, len(paths))
	for _, path := range paths {
		go func() {
			stream, err := r.negotiateSiteHTTP(racing, id, path)
			results <- result{stream, err}
		}()
	}
	var winner network.Stream
	for range paths {
		result := <-results
		if result.err != nil {
			continue
		}
		if winner == nil {
			winner = result.stream
			cancel()
		} else {
			_ = result.stream.Reset()
		}
	}
	if winner == nil || ctx.Err() != nil || !r.gater.privateConnectionAllowed(id, winner.Conn().RemoteMultiaddr(), winner.Conn().LocalMultiaddr()) {
		if winner != nil {
			_ = winner.Reset()
		}
		return nil, ErrPeerUnavailable
	}
	r.rememberHTTPPath(id, winner.Conn().ID(), signature)
	return winner, nil
}
