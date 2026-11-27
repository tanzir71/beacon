package main

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"

	"github.com/tanzir71/beacon/internal/app/delivery"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/i18n"
	peerlinks "github.com/tanzir71/beacon/internal/links"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

// messagePaths supplies the Beacon lane. Events adds its owned Internet lane.
func (runtime *peerRuntime) messagePaths(ctx context.Context, _ string) ([]events.DeliveryPath, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return []events.DeliveryPath{{Kind: events.PathBeacon, Deliver: func(ctx context.Context, recipient string, payload []byte) (events.DeliveryResult, error) {
		if !runtime.peerPathsAllowed() {
			return events.DeliveryResult{}, events.ErrNoPath
		}
		err := runtime.links.Send(ctx, recipient, payload)
		if errors.Is(err, peerlinks.ErrPeerUnavailable) || errors.Is(err, peerlinks.ErrNotRunning) || errors.Is(err, peerlinks.ErrBusy) {
			return events.DeliveryResult{}, events.ErrNoPath
		}
		return events.DeliveryResult{Acknowledged: err == nil}, err
	}}}, nil
}

func (runtime *peerRuntime) deliveryPolicy() delivery.Policy {
	configuration := runtime.config()
	return delivery.Policy{Mode: configuration.Messages.DeliveryMode, Cautious: configuration.Safety.Cautious, MailboxOnly: configuration.Safety.MailboxOnly, InternetPaused: runtime.drill.InternetPaused()}
}

// applyDeliveryConfiguration is independent of Sites reconfiguration. Existing
// dashboard callbacks read the live policy, so this needs no UI republication.
func applyDeliveryConfiguration(live *atomic.Pointer[config.Config], updated config.Config, restart func() error) error {
	previous := live.Load()
	if previous == nil || !(delivery.Policy{Mode: updated.Messages.DeliveryMode, Cautious: updated.Safety.Cautious, MailboxOnly: updated.Safety.MailboxOnly}).Valid() {
		return i18n.Errorf("paths.changeUnavailable")
	}
	if previous.Messages == updated.Messages && previous.Safety == updated.Safety {
		return nil
	}
	current := *previous
	current.Messages, current.Safety = updated.Messages, updated.Safety
	live.Store(&current)
	return restart()
}

func (runtime *peerRuntime) deliveryPaths(ctx context.Context) (dashboard.DeliveryPaths, error) {
	if err := ctx.Err(); err != nil {
		return dashboard.DeliveryPaths{}, err
	}
	policy := runtime.deliveryPolicy()
	dialing := runtime.links.DialSnapshot()
	internet := runtime.events.InternetStatus()
	return dashboard.DeliveryPaths{
		Policy: policy,
		LAN: dashboard.PathState{Supported: true, Allowed: runtime.allowLAN && policy.Allows("beacon", false),
			Running: dialing.Available, Connections: dialing.ConnectedPeers},
		Internet: dashboard.PathState{Supported: internet.Supported, Allowed: policy.Allows("internet", false), Running: internet.Ready > 0, Connections: internet.Ready},
		Dialing:  &dialing,
	}, nil
}

func (runtime *peerRuntime) savedDeliveryPaths(path string) func(context.Context) (dashboard.DeliveryPaths, error) {
	return func(ctx context.Context) (dashboard.DeliveryPaths, error) {
		snapshot, err := runtime.deliveryPaths(ctx)
		if err != nil {
			return snapshot, err
		}
		// An invalid/unreadable edit does not erase the last active policy.
		if path != "" {
			if saved, err := config.Load(path); err == nil {
				snapshot.SavedMode = saved.Messages.DeliveryMode
			}
		}
		return snapshot, nil
	}
}

// deliveryModeSaver changes only the saved preference. The existing validated
// config watcher owns application/restart; snapshots report the active policy.
func deliveryModeSaver(path string) func(context.Context, string) error {
	var changes sync.Mutex
	return func(ctx context.Context, mode string) error {
		changes.Lock()
		defer changes.Unlock()
		if err := ctx.Err(); err != nil {
			return err
		}
		if path == "" {
			return i18n.Errorf("paths.changeUnavailable")
		}
		configuration, err := config.Load(path)
		if err != nil {
			return err
		}
		configuration.Messages.DeliveryMode = mode
		return config.Save(path, configuration)
	}
}
