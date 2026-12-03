package links

import (
	"context"
	"net/netip"
	"sync"
	"time"

	ma "github.com/multiformats/go-multiaddr"
)

// One attempt's original observer/list validity bounds its connection phase.
// After authenticated handoff the established-source policy owns the connection;
// these short dependency watches are stopped and cannot renew the dial window.
type nativeDialRoute struct {
	public  string
	address ma.Multiaddr
	localIP netip.Addr
	ctx     context.Context
	cancel  context.CancelFunc
	stops   []func() bool
	once    sync.Once
}

func (g *lanGater) bindNativeDial(lifetime context.Context, public string, address ma.Multiaddr) *nativeDialRoute {
	now := time.Now()
	proof, known := g.nativeBeaconProof(public, address, now)
	if !known || !g.ordinaryLANAllowed() {
		return nil
	}
	ctx, cancel := context.WithDeadline(lifetime, proof.until)
	route := &nativeDialRoute{public: public, address: address, localIP: proof.localIP, ctx: ctx, cancel: cancel}
	dependencies := []context.Context{proof.observer.lifetime, proof.observer.identified.source.ctx}
	for index := 0; index < proof.count; index++ {
		dependency := proof.authorities[index].Context(now)
		if dependency == nil {
			cancel()
			break
		}
		dependencies = append(dependencies, dependency)
	}
	for _, dependency := range dependencies {
		if dependency.Err() != nil {
			cancel()
			break
		}
		route.stops = append(route.stops, context.AfterFunc(dependency, cancel))
	}
	return route
}

func (r *nativeDialRoute) close() {
	if r == nil {
		return
	}
	r.once.Do(func() {
		for _, stop := range r.stops {
			stop()
		}
		r.cancel()
		r.stops = nil
	})
}

func (g *lanGater) nativeDialCurrent(route *nativeDialRoute) bool {
	if route == nil || route.ctx.Err() != nil || !g.ordinaryLANAllowed() {
		return false
	}
	proof, known := g.nativeBeaconProof(route.public, route.address, time.Now())
	return known && proof.localIP == route.localIP
}
