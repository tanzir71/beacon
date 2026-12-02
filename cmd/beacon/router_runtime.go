package main

import (
	"context"

	"github.com/tanzir71/beacon/internal/links/router"
)

func (runtime *peerRuntime) routerSnapshot(ctx context.Context) (router.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return router.Snapshot{}, err
	}
	return runtime.links.RouterMappingSnapshot(), nil
}

func (runtime *peerRuntime) enableRouter(ctx context.Context, confirmed bool) error {
	if !confirmed {
		return router.ErrConsent
	}
	if !runtime.allowLAN || !runtime.links.Ready() || !runtime.peerInternetPathsAllowed() {
		return router.ErrUnavailable
	}
	return runtime.router.Enable(ctx, confirmed)
}

func (runtime *peerRuntime) disableRouter(ctx context.Context) error {
	return runtime.router.Disable(ctx)
}
