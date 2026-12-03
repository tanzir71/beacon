package main

import (
	"context"
	"time"

	"github.com/tanzir71/beacon/internal/links/reach"
)

func (runtime *peerRuntime) networkReach(ctx context.Context) (reach.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return reach.Snapshot{}, err
	}
	var observations []reach.Snapshot
	if runtime.links != nil {
		observations = append(observations, runtime.links.ReachSnapshot())
	}
	if runtime.events != nil {
		observations = append(observations, runtime.events.InternetReachSnapshot())
	}
	return reach.Merge(time.Now(), observations...), nil
}
