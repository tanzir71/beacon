package links

import (
	"sync"

	"github.com/libp2p/go-libp2p/core/network"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/policy"
)

type sharedResourceManager struct {
	network.ResourceManager
	budget *policy.ConnectionBudget
	isWAN  func(ma.Multiaddr) bool
}
type sharedConnectionScope struct {
	network.ConnManagementScope
	release func()
	once    sync.Once
}

func shareConnectionBudget(base network.ResourceManager, budget *policy.ConnectionBudget, isWAN ...func(ma.Multiaddr) bool) network.ResourceManager {
	rm := &sharedResourceManager{ResourceManager: base, budget: budget}
	if len(isWAN) > 0 {
		rm.isWAN = isWAN[0]
	}
	return rm
}
func (rm *sharedResourceManager) OpenConnection(direction network.Direction, useFD bool, address ma.Multiaddr) (network.ConnManagementScope, error) {
	kind := policy.LANConnection
	if rm.isWAN != nil && rm.isWAN(address) {
		kind = policy.PeerInternetConnection
	}
	release, ok := rm.budget.Acquire(kind)
	if !ok {
		return nil, ErrBusy
	}
	scope, err := rm.ResourceManager.OpenConnection(direction, useFD, address)
	if err != nil {
		release()
		return nil, err
	}
	return &sharedConnectionScope{ConnManagementScope: scope, release: release}, nil
}
func (scope *sharedConnectionScope) Done() {
	scope.once.Do(func() { scope.ConnManagementScope.Done(); scope.release() })
}
