package links

import (
	"testing"

	"github.com/libp2p/go-libp2p/core/network"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestLANResourceScopesShareInternetConnectionCapacity(t *testing.T) {
	base, err := newResourceManager()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = base.Close() }()
	budget := policy.NewConnectionBudget()
	rm := shareConnectionBudget(base, budget)
	var done []func()
	defer func() {
		for _, release := range done {
			release()
		}
	}()
	for range 4 {
		release, ok := budget.Acquire(policy.InternetConnection)
		if !ok {
			t.Fatal("Internet capacity unavailable")
		}
		done = append(done, release)
	}
	for range 28 {
		scope, err := rm.OpenConnection(network.DirInbound, false, ma.StringCast("/ip4/127.0.0.1/tcp/1"))
		if err != nil {
			t.Fatal(err)
		}
		done = append(done, scope.Done)
	}
	if scope, err := rm.OpenConnection(network.DirOutbound, false, ma.StringCast("/ip4/127.0.0.1/tcp/1")); err == nil {
		scope.Done()
		t.Fatal("LAN bypassed shared 32-connection cap")
	}
	done[4]()
	done[4]()
	if got := budget.Snapshot(); got.Total != 31 || got.Internet != 4 {
		t.Fatal("scope retirement corrupted shared counters", got)
	}
	scope, err := rm.OpenConnection(network.DirOutbound, false, ma.StringCast("/ip4/127.0.0.1/tcp/1"))
	if err != nil {
		t.Fatal("retired scope not released", err)
	}
	defer scope.Done()
}
