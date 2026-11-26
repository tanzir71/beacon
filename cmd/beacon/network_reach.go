package main

import (
	"context"

	"github.com/tanzir71/beacon/internal/links/reach"
)

func (runtime *peerRuntime) networkReach(ctx context.Context) (reach.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return reach.Snapshot{}, err
	}
	return runtime.links.ReachSnapshot(), nil
}
