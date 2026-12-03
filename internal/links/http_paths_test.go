package links

import (
	"context"
	"io"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/protocol"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestSiteHTTPPathSelectionSmoke(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	client := loopbackService(t, "tcp", nil)
	client.listenForTest = append(client.listenForTest, ma.StringCast("/ip4/127.0.0.1/udp/0/quic-v1"))
	fast, slow := loopbackService(t, "quic-v1", nil), loopbackService(t, "tcp", nil)
	// Two real secured sockets for one authenticated identity. Only protocol
	// acknowledgement delay is controlled; all HTTP exchanges use production code.
	slow.opts.Identity = fast.opts.Identity
	var failFast, allow atomic.Bool
	allow.Store(true)
	client.opts.AllowOutbound = allow.Load
	var fastPosts, slowPosts, slowNegotiations, fastRequests atomic.Int32
	fast.opts.ServePeerHTTP = func(_ context.Context, _ string, w http.ResponseWriter, r *http.Request) {
		fastRequests.Add(1)
		if r.Method == http.MethodPost {
			fastPosts.Add(1)
		}
		if failFast.Load() {
			_, _ = w.Write(make([]byte, policy.PeerHTTP().ResponseBytes+1))
			return
		}
		_, _ = io.WriteString(w, "fast path")
	}
	slow.opts.ServePeerHTTP = func(_ context.Context, _ string, w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			slowPosts.Add(1)
		}
		_, _ = io.WriteString(w, "fallback path")
	}
	for _, service := range []*Service{client, fast, slow} {
		startTestService(t, service)
	}
	slow.scope.h.RemoveStreamHandler(httpProtocol)
	slow.scope.h.SetStreamHandlerMatch(httpProtocol, func(id protocol.ID) bool {
		if id != httpProtocol {
			return false
		}
		slowNegotiations.Add(1)
		select {
		case <-time.After(80 * time.Millisecond):
		case <-ctx.Done():
		}
		return true
	}, slow.peerHTTPHandler(slow.scope))
	for _, source := range []*Service{fast, slow} {
		var selected []string
		for _, address := range client.Addresses() {
			parsed := ma.StringCast(address)
			_, err := parsed.ValueForProtocol(ma.P_QUIC_V1)
			if source == fast && err == nil || source == slow && err != nil {
				selected = append(selected, address)
			}
		}
		if err := source.ConnectLAN(ctx, client.scope.localID.String(), selected); err != nil {
			t.Fatal(err)
		}
	}
	paths := client.scope.httpPathCandidates(fast.scope.localID, nil)
	if len(paths) != 2 {
		t.Fatal("missing independent secured TCP/QUIC paths", len(paths))
	}
	// A deliberate request may renew old reach evidence on an already admitted
	// secured socket. Expired display evidence must not prevent that request.
	client.scope.mu.Lock()
	for id, evidence := range client.scope.observed {
		evidence.LastSeen = time.Now().Add(-2 * time.Minute)
		client.scope.observed[id] = evidence
	}
	client.scope.mu.Unlock()
	public := fast.opts.Identity.NostrPublicKey().Hex()
	get := func() string {
		t.Helper()
		request, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+public+"/site/", nil)
		response, err := client.RoundTripSiteHTTP(ctx, public, request)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()
		body, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	if body := get(); body != "fast path" {
		t.Fatal("did not select the quickest responding route", body)
	}
	compared := slowNegotiations.Load()
	if body := get(); body != "fast path" || slowNegotiations.Load() != compared {
		t.Fatal("fresh choice was not reused", body, compared, slowNegotiations.Load())
	}
	failFast.Store(true)
	request, _ := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+public+"/site/", nil)
	if response, err := client.RoundTripSiteHTTP(ctx, public, request); err == nil {
		_ = response.Body.Close()
		t.Fatal("failed mutation reported success")
	}
	if fastPosts.Load() != 1 || slowPosts.Load() != 0 {
		t.Fatal("ambiguous form request was replayed", fastPosts.Load(), slowPosts.Load())
	}
	failedRequests := fastRequests.Load()
	if body := get(); body != "fallback path" || fastRequests.Load() != failedRequests {
		t.Fatal("safe GET did not fall back", body)
	}
	allow.Store(false)
	request, _ = http.NewRequestWithContext(ctx, http.MethodGet, "http://"+public+"/site/", nil)
	if response, err := client.RoundTripSiteHTTP(ctx, public, request); err == nil {
		_ = response.Body.Close()
		t.Fatal("cached path bypassed withdrawn policy")
	}
}
