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
}
type sharedConnectionScope struct {
	network.ConnManagementScope
	release func()
	once    sync.Once
}

func shareConnectionBudget(base network.ResourceManager, budget *policy.ConnectionBudget) network.ResourceManager {
	return &sharedResourceManager{ResourceManager: base, budget: budget}
}
func (rm *sharedResourceManager) OpenConnection(direction network.Direction, useFD bool, address ma.Multiaddr) (network.ConnManagementScope, error) {
	release, ok := rm.budget.Acquire(policy.LANConnection)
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
