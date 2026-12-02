package links

import (
	"context"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/links/router"
)

type mappingSmokeGateway struct {
	mu            sync.Mutex
	grant         router.Grant
	ports         map[routerMappingKey]bool
	live          map[routerMappingKey]router.Lease
	adds, removes int
	closed        bool
	block         chan struct{}
	interrupted   chan struct{}
}

func (*mappingSmokeGateway) LocalIP() netip.Addr { return netip.MustParseAddr("127.0.0.1") }
func (g *mappingSmokeGateway) Add(ctx context.Context, protocol string, port uint16, previous router.Lease) (router.Lease, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	key := routerMappingKey{protocol, port}
	if ctx.Err() != nil || !g.grant.Enabled() || !g.ports[key] || g.closed {
		return previous, router.ErrConsent
	}
	if g.block != nil {
		g.block <- struct{}{}
		g.block = nil
		<-ctx.Done()
		close(g.interrupted)
		return previous, ctx.Err()
	}
	lease := router.Lease{Protocol: protocol, Internal: port, External: netip.AddrPortFrom(netip.MustParseAddr("203.0.113.9"), port), Expires: time.Now().Add(router.LeaseDuration), Confirmed: true}
	g.adds++
	g.live[key] = lease
	return lease, nil
}
func (g *mappingSmokeGateway) Remove(ctx context.Context, lease router.Lease) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	delete(g.live, routerMappingKey{lease.Protocol, lease.Internal})
	g.removes++
	return nil
}
func (g *mappingSmokeGateway) Close() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.closed = true
	return nil
}

func TestRouterMappingOwnerLifecycleSmoke(t *testing.T) {
	permission := router.NewSession()
	defer permission.Close()
	var allowed atomic.Bool
	allowed.Store(true)
	var discoveries atomic.Int32
	device := &mappingSmokeGateway{ports: make(map[routerMappingKey]bool), live: make(map[routerMappingKey]router.Lease)}
	s := loopbackService(t, "tcp", nil)
	s.listenForTest = append(s.listenForTest, ma.StringCast("/ip4/127.0.0.1/udp/0/quic-v1"))
	s.opts.RouterMapping = permission
	s.opts.AllowWAN = allowed.Load
	s.opts.RouterFactory = func(ctx context.Context, grant router.Grant, listeners []ma.Multiaddr, budget *policy.ConnectionBudget) (router.Gateway, error) {
		discoveries.Add(1)
		device.grant = grant
		for _, address := range listeners {
			endpoint, protocol, valid := policy.DirectEndpoint(address)
			if !valid || endpoint.Addr() != device.LocalIP() {
				continue
			}
			kind := "tcp"
			if protocol == ma.P_QUIC_V1 {
				kind = "udp"
			}
			device.ports[routerMappingKey{kind, endpoint.Port()}] = true
		}
		return device, nil
	}
	stop, done := startTestService(t, s)
	if snapshot := s.RouterMappingSnapshot(); !snapshot.Valid() || snapshot.Enabled || discoveries.Load() != 0 {
		t.Fatal("default off performed router work", snapshot)
	}
	stop()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := permission.Enable(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	stop, done = startTestService(t, s)
	wait := func(label string, check func(router.Snapshot) bool) {
		t.Helper()
		deadline := time.Now().Add(4 * time.Second)
		for {
			facts := s.RouterMappingSnapshot()
			if !facts.Valid() {
				t.Fatal("invalid owner snapshot", facts)
			}
			if check(facts) {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal(label, facts)
			}
			time.Sleep(time.Millisecond)
		}
	}
	wait("actual TCP and QUIC listeners were not mapped", func(f router.Snapshot) bool { return f.Active && f.Mappings == 2 })
	if s.opts.Connections.Limit() != 32 {
		t.Fatal("mapping borrowed lighthouse admission")
	}
	hasMapped := func() bool {
		for _, address := range s.Addresses() {
			if strings.Contains(address, "/ip4/203.0.113.9/") {
				return true
			}
		}
		return false
	}
	if !hasMapped() {
		t.Fatal("confirmed entries missing from signed publication candidates", s.Addresses())
	}
	device.mu.Lock()
	started, interrupted := make(chan struct{}, 1), make(chan struct{})
	device.block, device.interrupted = started, interrupted
	device.mu.Unlock()
	s.RefreshPolicy()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("renewal did not enter controlled gateway")
	}
	allowed.Store(false)
	s.RefreshPolicy()
	select {
	case <-interrupted:
	case <-time.After(time.Second):
		t.Fatal("policy pause left a renewing gateway call running")
	}
	if hasMapped() {
		t.Fatal("paused mapping stayed publishable")
	}
	wait("policy pause did not remove entries", func(f router.Snapshot) bool { return f.State == "paused" && f.Owned == 0 })
	allowed.Store(true)
	s.RefreshPolicy()
	wait("permission did not resume under its same session", func(f router.Snapshot) bool { return f.Active && f.Mappings == 2 })
	old := permission.Capture()
	if err := permission.Disable(t.Context()); err != nil {
		t.Fatal(err)
	}
	if hasMapped() {
		t.Fatal("revoked grant stayed publishable")
	}
	if err := permission.Enable(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	if old.Enabled() {
		t.Fatal("new permission revived former owner")
	}
	if hasMapped() {
		t.Fatal("old owner borrowed later permission")
	}
	stop()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	device.mu.Lock()
	defer device.mu.Unlock()
	if !device.closed || len(device.live) != 0 || device.removes != 4 || device.adds != 4 {
		t.Fatal("owner did not clean and join", device.closed, device.live, device.adds, device.removes)
	}
	if counts := s.opts.Connections.Snapshot(); counts.Total != 0 {
		t.Fatal("owner retained connection admission", counts)
	}
}
