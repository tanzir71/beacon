package main

import (
	"context"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
)

func (runtime *peerRuntime) lighthouseSnapshot(ctx context.Context) (lighthouse.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return lighthouse.Snapshot{}, err
	}
	return runtime.links.LighthouseSnapshot(), nil
}

func (runtime *peerRuntime) enableLighthouse(ctx context.Context, role string, confirmed bool) error {
	if role == lighthouse.Mailbox && (runtime.events == nil || !runtime.events.Ready()) {
		return i18n.Errorf("lighthouse.errorUnavailable")
	}
	if !runtime.allowLAN || !runtime.links.Ready() || (!runtime.peerPathsAllowed() && !runtime.peerInternetPathsAllowed() && (role != lighthouse.Mailbox || !runtime.peerMailboxPathsAllowed())) {
		return i18n.Errorf("lighthouse.errorUnavailable")
	}
	return runtime.lighthouse.Enable(ctx, role, confirmed)
}

func (runtime *peerRuntime) disableLighthouse(ctx context.Context) error {
	return runtime.lighthouse.Disable(ctx)
}

func (runtime *peerRuntime) disableLighthouseRole(ctx context.Context, role string) error {
	return runtime.lighthouse.DisableRole(ctx, role)
}

// The existing Links worker joins its former transport before applying another
// permission epoch. Contacts and Events keep their own independent lifetimes.
func (runtime *peerRuntime) runLighthouseTransport(ctx context.Context) error {
	if runtime.lighthouse == nil && runtime.router == nil {
		return runtime.links.Run(ctx)
	}
	for ctx.Err() == nil {
		var lighthouseGeneration, routerGeneration uint64
		var lighthouseChanged, routerChanged <-chan struct{}
		if runtime.lighthouse != nil {
			lighthouseGeneration = runtime.lighthouse.Capture().Generation
			lighthouseChanged = runtime.lighthouse.Changed()
		}
		if runtime.router != nil {
			routerGeneration = runtime.router.Capture().Generation
			routerChanged = runtime.router.Changed()
		}
		owned, cancel := context.WithCancel(ctx)
		done := make(chan error, 1)
		go func() {
			var err error
			defer func() {
				if recover() != nil {
					err = i18n.Errorf("lighthouse.errorWorker")
				}
				done <- err
			}()
			err = runtime.links.Run(owned)
		}()
		restart := false
		for !restart {
			select {
			case err := <-done:
				cancel()
				return err
			case <-ctx.Done():
				cancel()
				return <-done
			case <-lighthouseChanged:
				if runtime.lighthouse.Capture().Generation == lighthouseGeneration {
					continue
				}
				cancel()
				if err := <-done; err != nil {
					return err
				}
				restart = true
			case <-routerChanged:
				if runtime.router.Capture().Generation == routerGeneration {
					continue
				}
				cancel()
				if err := <-done; err != nil {
					return err
				}
				restart = true
			}
		}
		cancel()
	}
	return nil
}
