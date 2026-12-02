package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/netip"
	"os"
	"sync"
	"testing"
	"time"

	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/links/router"
)

// Only the router is replaced. The command, operator HTTP boundary, app owner,
// native peer listeners and transport restart/join path remain real.
type routerCommandSmokeTracker struct {
	mu                                 sync.Mutex
	discoveries, live, removed, closed int
}
type routerCommandSmokeGateway struct {
	tracker *routerCommandSmokeTracker
	grant   router.Grant
	local   netip.Addr
	ports   map[string]map[uint16]bool
	live    map[string]map[uint16]bool
}

func (track *routerCommandSmokeTracker) discover(ctx context.Context, grant router.Grant, listeners []ma.Multiaddr, _ *policy.ConnectionBudget) (router.Gateway, error) {
	if ctx.Err() != nil || !grant.Enabled() {
		return nil, router.ErrConsent
	}
	g := &routerCommandSmokeGateway{tracker: track, grant: grant, ports: map[string]map[uint16]bool{"tcp": {}, "udp": {}}, live: map[string]map[uint16]bool{"tcp": {}, "udp": {}}}
	for _, address := range listeners {
		endpoint, _, valid := policy.DirectEndpoint(address)
		if valid && endpoint.Addr().Is4() && !endpoint.Addr().IsUnspecified() {
			g.local = endpoint.Addr()
			if !g.local.IsLoopback() {
				break
			}
		}
	}
	if !g.local.IsValid() {
		return nil, router.ErrUnavailable
	}
	for _, address := range listeners {
		endpoint, protocol, valid := policy.DirectEndpoint(address)
		if !valid || endpoint.Addr() != g.local {
			continue
		}
		kind := "tcp"
		if protocol == ma.P_QUIC_V1 {
			kind = "udp"
		}
		g.ports[kind][endpoint.Port()] = true
	}
	track.mu.Lock()
	track.discoveries++
	track.mu.Unlock()
	return g, nil
}
func (g *routerCommandSmokeGateway) LocalIP() netip.Addr { return g.local }
func (g *routerCommandSmokeGateway) Add(ctx context.Context, protocol string, port uint16, old router.Lease) (router.Lease, error) {
	g.tracker.mu.Lock()
	defer g.tracker.mu.Unlock()
	if ctx.Err() != nil || !g.grant.Enabled() || !g.ports[protocol][port] {
		return old, router.ErrConsent
	}
	if !g.live[protocol][port] {
		g.live[protocol][port] = true
		g.tracker.live++
	}
	return router.Lease{Protocol: protocol, Internal: port, External: netip.AddrPortFrom(netip.MustParseAddr("203.0.113.9"), port), Expires: time.Now().Add(router.LeaseDuration), Confirmed: true}, nil
}
func (g *routerCommandSmokeGateway) Remove(ctx context.Context, lease router.Lease) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	g.tracker.mu.Lock()
	defer g.tracker.mu.Unlock()
	if g.live[lease.Protocol][lease.Internal] {
		delete(g.live[lease.Protocol], lease.Internal)
		g.tracker.live--
		g.tracker.removed++
	}
	return nil
}
func (g *routerCommandSmokeGateway) Close() error {
	g.tracker.mu.Lock()
	defer g.tracker.mu.Unlock()
	g.tracker.closed++
	return nil
}

func TestRouterCommandActualSessionSmoke(t *testing.T) {
	track := &routerCommandSmokeTracker{}
	application := startPathApplication(t, track.discover)
	before, err := os.ReadFile(application.Config)
	if err != nil {
		t.Fatal(err)
	}
	call := func(args ...string) router.Snapshot {
		t.Helper()
		var out, diagnostic bytes.Buffer
		if code := areaCommand("network", append(append([]string{"router"}, args...), "--state", application.State), &out, &diagnostic); code != 0 {
			t.Fatal(code, diagnostic.String())
		}
		var facts router.Snapshot
		if err := json.Unmarshal(out.Bytes(), &facts); err != nil || !facts.Valid() {
			t.Fatal("invalid command state", out.String(), err)
		}
		return facts
	}
	wait := func(label string, check func(router.Snapshot) bool) {
		t.Helper()
		deadline := time.Now().Add(6 * time.Second)
		for {
			facts := call("status")
			if check(facts) {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal(label, facts)
			}
			time.Sleep(time.Millisecond)
		}
	}
	wait("router owner unavailable", func(f router.Snapshot) bool { return f.Available })
	if initial := call("status"); initial.Enabled || initial.Active {
		t.Fatal("fresh session enabled mapping", initial)
	}
	for _, args := range [][]string{{"start"}, {"start", "--confirm", "true"}, {"start", "--role", "relay", "--confirm", "router"}} {
		var out, diagnostic bytes.Buffer
		if code := areaCommand("network", append(append([]string{"router"}, args...), "--state", application.State), &out, &diagnostic); code != 2 {
			t.Fatal("ambiguous grant reached running owner", args, code)
		}
	}
	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodPost} {
		endpoint := application.URL + "/_beacon/api/network/router"
		if method == http.MethodPost {
			endpoint += "/start"
		}
		request, err := http.NewRequestWithContext(t.Context(), method, endpoint, nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if response.StatusCode != http.StatusForbidden || response.Header.Get("Cache-Control") != "no-store" || bytes.Contains(body, []byte(`"enabled"`)) {
			t.Fatal("router state escaped operator boundary", method, response.StatusCode, string(body))
		}
	}
	track.mu.Lock()
	discoveries := track.discoveries
	track.mu.Unlock()
	if discoveries != 0 {
		t.Fatal("default off touched router", discoveries)
	}
	started := call("start", "--confirm", "router")
	if !started.Enabled {
		t.Fatal("exact consent was lost", started)
	}
	wait("accepted mapping never became active", func(f router.Snapshot) bool { return f.Active && f.Mappings == 2 && f.Generation == started.Generation })
	api, err := newLocalAPI(application.State)
	if err != nil {
		t.Fatal(err)
	}
	defer api.client.CloseIdleConnections()
	var roles lighthouseCommandFacts
	if err := api.get(t.Context(), "/_beacon/api/network/lighthouse", &roles); err != nil || roles.Enabled || roles.ConnectionLimit != 32 {
		t.Fatal("router access changed serving permission", roles, err)
	}
	if stopped := call("stop"); stopped.Enabled || stopped.Active {
		t.Fatal("stop did not revoke grant", stopped)
	}
	wait("former owner not joined", func(f router.Snapshot) bool { return f.Available && !f.Enabled && f.Owned == 0 })
	track.mu.Lock()
	live, removed, closed := track.live, track.removed, track.closed
	track.mu.Unlock()
	if live != 0 || removed != 2 || closed != 1 {
		t.Fatal("session did not remove its entries", live, removed, closed)
	}
	if after, err := os.ReadFile(application.Config); err != nil || !bytes.Equal(before, after) {
		t.Fatal("session exposure was saved", err)
	}
}
