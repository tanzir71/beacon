package links

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/transport"
	ma "github.com/multiformats/go-multiaddr"
)

// A cancelled swarm request can finish before its backend dial releases the
// peer reservation. Model that cleanup interval with a real resource manager.
type retiringDialTransport struct {
	transport.Transport
	resources network.ResourceManager
	entered   chan peer.ID
	retire    <-chan struct{}
}

func (backend *retiringDialTransport) Dial(ctx context.Context, address ma.Multiaddr, id peer.ID) (transport.CapableConn, error) {
	scope, err := backend.resources.OpenConnection(network.DirOutbound, false, address)
	if err != nil {
		return nil, err
	}
	defer scope.Done()
	if err := scope.SetPeer(id); err != nil {
		return nil, err
	}
	backend.entered <- id
	<-backend.retire
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return nil, ErrRejected
}

func TestLANCanceledDialRetiresBeforeSamePeerReplacement(t *testing.T) {
	resources, err := newResourceManager()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resources.Close() }()
	retire := make(chan struct{})
	backend := &retiringDialTransport{resources: resources, entered: make(chan peer.ID, 4), retire: retire}
	gater := &lanGater{}
	// TCP and QUIC share ownership even though they are separate transports.
	tcpDialer := &dialLimitedTransport{Transport: backend, gater: gater}
	quicDialer := &dialLimitedTransport{Transport: backend, gater: gater}
	address := ma.StringCast("/ip4/127.0.0.1/tcp/1")
	samePeer, otherPeer := testIdentity(t).PeerID(), testIdentity(t).PeerID()
	for _, id := range []peer.ID{samePeer, otherPeer} {
		revoke, err := gater.authorize(t.Context(), peer.AddrInfo{ID: id, Addrs: []ma.Multiaddr{address}}, dialExplicit, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer revoke()
	}
	var workers sync.WaitGroup
	var retireOnce sync.Once
	join := func() { retireOnce.Do(func() { close(retire) }); workers.Wait() }
	defer join()
	launch := func(ctx context.Context, dialer *dialLimitedTransport, id peer.ID) <-chan error {
		result := make(chan error, 1)
		workers.Go(func() { _, err := dialer.Dial(ctx, address, id); result <- err })
		return result
	}
	oldContext, cancelOld := context.WithCancel(t.Context())
	defer cancelOld()
	launch(oldContext, tcpDialer, samePeer)
	if id := <-backend.entered; id != samePeer {
		t.Fatal("initial dial was not admitted")
	}
	cancelOld()
	freshContext, cancelFresh := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancelFresh()
	fresh := launch(freshContext, quicDialer, samePeer)
	launch(t.Context(), tcpDialer, otherPeer)
	select {
	case id := <-backend.entered:
		if id != otherPeer {
			t.Fatal("same-peer replacement reserved a second slot before cancelled transport cleanup")
		}
	case <-freshContext.Done():
		t.Fatal("one peer's retiring dial blocked another peer")
	}
	select {
	case id := <-backend.entered:
		t.Fatalf("replacement dial reached its backend before retirement: %s", id)
	case err := <-fresh:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal("waiting replacement lost its caller deadline", err)
		}
	}
	gater.mu.Lock()
	count := gater.allowedDials
	gater.mu.Unlock()
	if count != 2 {
		t.Fatal("waiting replacement consumed a transport dial credit")
	}
	join()
	if _, err := quicDialer.Dial(t.Context(), address, samePeer); !errors.Is(err, ErrRejected) {
		t.Fatal("retired ownership blocked a subsequent dial", err)
	}
	gater.mu.Lock()
	defer gater.mu.Unlock()
	if gater.allowedDials != 3 || len(gater.pendingDials) != 0 {
		t.Fatal("completed dial leaked ownership or lost actual dial accounting")
	}
}
