package main

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"fiatjaf.com/nostr"

	"github.com/tanzir71/beacon/internal/app/delivery"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/i18n"
	peerlinks "github.com/tanzir71/beacon/internal/links"
	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

// messagePaths supplies current peer families. Events combines the direct
// Internet offer with its independently owned WSS backend under one lane.
func (runtime *peerRuntime) messagePaths(ctx context.Context, recipient string) ([]events.DeliveryPath, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if runtime.events != nil && runtime.events.Ready() {
		if _, err := nostr.PubKeyFromHex(recipient); err == nil {
			if route, err := runtime.events.HostedRouteHint(ctx, recipient); err != nil {
				return nil, err
			} else if route.ExpiresAt > 0 {
				return runtime.phoneMessagePaths(ctx, runtime.identity.NostrPublicKey().Hex(), recipient)
			}
		}
	}
	paths := make([]events.DeliveryPath, 0, 3)
	for _, kind := range []events.PathKind{events.PathBeacon, events.PathInternet} {
		paths = append(paths, events.DeliveryPath{Kind: kind, Deliver: func(ctx context.Context, recipient string, payload []byte) (events.DeliveryResult, error) {
			allowed := runtime.peerPathsAllowed()
			if kind == events.PathInternet {
				allowed = runtime.peerInternetPathsAllowed()
			}
			if !allowed {
				return events.DeliveryResult{}, events.ErrNoPath
			}
			err := runtime.links.SendVia(ctx, string(kind), recipient, payload)
			if errors.Is(err, peerlinks.ErrPeerUnavailable) || errors.Is(err, peerlinks.ErrNotRunning) || errors.Is(err, peerlinks.ErrBusy) {
				return events.DeliveryResult{}, events.ErrNoPath
			}
			return events.DeliveryResult{Acknowledged: err == nil}, err
		}})
	}
	if runtime.allowLAN && runtime.deliveryPolicy().Allows("beacon", true) {
		if targets, err := runtime.links.MailboxTargets(ctx); err == nil && len(targets) > 0 {
			paths = append(paths, events.DeliveryPath{Kind: events.PathBeaconMailbox, Deliver: runtime.deliverToMailbox})
		}
	}
	return paths, nil
}

func (runtime *peerRuntime) deliverToMailbox(ctx context.Context, recipient string, payload []byte) (events.DeliveryResult, error) {
	return runtime.deliverMailbox(ctx, recipient, payload, false)
}

func (runtime *peerRuntime) deliverToHostedMailbox(ctx context.Context, recipient string, payload []byte) (events.DeliveryResult, error) {
	return runtime.deliverMailbox(ctx, recipient, payload, true)
}

func (runtime *peerRuntime) deliverMailbox(ctx context.Context, recipient string, payload []byte, hosted bool) (events.DeliveryResult, error) {
	if !runtime.allowLAN || !runtime.deliveryPolicy().Allows("beacon", true) {
		return events.DeliveryResult{}, events.ErrNoPath
	}
	targets, err := runtime.links.MailboxTargets(ctx)
	if err != nil || len(targets) == 0 {
		return events.DeliveryResult{}, events.ErrNoPath
	}
	var outer nostr.Event
	if json.Unmarshal(payload, &outer) != nil {
		return events.DeliveryResult{}, events.ErrDeliveryPaths
	}
	for _, mailbox := range targets {
		if hosted && !runtime.links.HostedMailboxSupported(ctx, mailbox) {
			continue
		}
		if ctx.Err() != nil || !runtime.deliveryPolicy().Allows("beacon", true) {
			return events.DeliveryResult{}, events.ErrNoPath
		}
		value, err := runtime.links.StoreInMailbox(ctx, mailbox, payload)
		if err != nil {
			continue
		}
		if !events.VerifyMailboxAcceptance(value, mailbox, recipient, outer.ID.Hex(), time.Now()) {
			return events.DeliveryResult{}, events.ErrDeliveryPaths
		}
		return events.DeliveryResult{Accepted: true, Retained: &value}, nil
	}
	return events.DeliveryResult{}, events.ErrNoPath
}

func (runtime *peerRuntime) mailboxSources(ctx context.Context) ([]events.MailboxSource, error) {
	if !runtime.allowLAN || !runtime.deliveryPolicy().Allows("beacon", true) {
		return nil, nil
	}
	targets, err := runtime.links.MailboxTargets(ctx)
	if err != nil {
		return nil, err
	}
	sources := make([]events.MailboxSource, 0, len(targets))
	for _, mailbox := range targets {
		source := events.MailboxSource{Kind: events.PathBeaconMailbox, PublicKey: mailbox,
			Fetch: func(ctx context.Context, after string) (policy.MailboxPage, error) {
				if !runtime.allowLAN || !runtime.deliveryPolicy().Allows("beacon", true) {
					return policy.MailboxPage{}, events.ErrNoPath
				}
				return runtime.links.FetchMailbox(ctx, mailbox, after)
			},
			Remove: func(ctx context.Context, id string) error {
				if !runtime.allowLAN || !runtime.deliveryPolicy().Allows("beacon", true) {
					return events.ErrNoPath
				}
				return runtime.links.RemoveFromMailbox(ctx, mailbox, id)
			},
		}
		if runtime.links.HostedMailboxSupported(ctx, mailbox) {
			source.FetchHosted = func(ctx context.Context, claims []byte, after string) (policy.MailboxPage, error) {
				if !runtime.allowLAN || !runtime.deliveryPolicy().Allows("beacon", true) {
					return policy.MailboxPage{}, events.ErrNoPath
				}
				return runtime.links.FetchHostedMailbox(ctx, mailbox, claims, after)
			}
			source.RemoveHosted = func(ctx context.Context, claims []byte, items []policy.MailboxDelete) error {
				if !runtime.allowLAN || !runtime.deliveryPolicy().Allows("beacon", true) {
					return events.ErrNoPath
				}
				return runtime.links.RemoveHostedMailbox(ctx, mailbox, claims, items)
			}
		}
		sources = append(sources, source)
	}
	return sources, nil
}

func (runtime *peerRuntime) deliveryPolicy() delivery.Policy {
	configuration := runtime.config()
	return delivery.Policy{Mode: configuration.Messages.DeliveryMode, Cautious: configuration.Safety.Cautious, MailboxOnly: configuration.Safety.MailboxOnly, InternetPaused: runtime.drill.InternetPaused()}
}

// applyDeliveryConfiguration is independent of Sites reconfiguration. Existing
// dashboard callbacks read the live policy, so this needs no UI republication.
func applyDeliveryConfiguration(live *atomic.Pointer[config.Config], updated config.Config, refresh func() error) error {
	previous := live.Load()
	if previous == nil || !(delivery.Policy{Mode: updated.Messages.DeliveryMode, Cautious: updated.Safety.Cautious, MailboxOnly: updated.Safety.MailboxOnly}).Valid() {
		return i18n.Errorf("paths.changeUnavailable")
	}
	if previous.Messages.DeliveryMode == updated.Messages.DeliveryMode && previous.Safety == updated.Safety {
		return nil
	}
	current := *previous
	current.Messages, current.Safety = updated.Messages, updated.Safety
	live.Store(&current)
	return refresh()
}

func (runtime *peerRuntime) deliveryPaths(ctx context.Context) (dashboard.DeliveryPaths, error) {
	if err := ctx.Err(); err != nil {
		return dashboard.DeliveryPaths{}, err
	}
	viewPolicy := runtime.deliveryPolicy()
	dialing := runtime.links.DialSnapshot()
	internet := runtime.events.InternetStatus()
	traffic := runtime.traffic.Snapshot()
	resourceLimits := policy.ResourceHTTP()
	siteLimits := policy.SiteTransfers()
	fileLimits := policy.FileTransfers()
	relayLimits := policy.RelayTransfers()
	return dashboard.DeliveryPaths{
		Policy: viewPolicy,
		LAN: dashboard.PathState{Supported: true, Allowed: runtime.allowLAN && viewPolicy.Allows("beacon", false),
			Running: dialing.Available && runtime.peerPathsAllowed(), Connections: dialing.LANPeers},
		Internet: dashboard.PathState{Supported: internet.Supported || runtime.allowLAN, Allowed: viewPolicy.Allows("internet", false), Running: internet.Ready+dialing.InternetPeers > 0, Connections: internet.Ready + dialing.InternetPeers},
		Dialing:  &dialing,
		Traffic:  &traffic, ResourceLimits: &resourceLimits, SiteLimits: &siteLimits, FileLimits: &fileLimits, RelayLimits: &relayLimits,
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
				snapshot.SavedPolicy = &delivery.Policy{Mode: saved.Messages.DeliveryMode, Cautious: saved.Safety.Cautious, MailboxOnly: saved.Safety.MailboxOnly}
			}
		}
		return snapshot, nil
	}
}

// deliveryModeSaver changes only the saved preference. The existing validated
// config watcher owns application/restart; snapshots report the active policy.
func deliveryModeSaver(path string) func(context.Context, string) error {
	mode, _ := deliverySettingsSavers(path)
	return mode
}

// Both UI mutations share the same read/modify/save owner so neither can lose
// the other's valid changes. The config watcher remains the sole apply owner.
func deliverySettingsSavers(path string) (func(context.Context, string) error, func(context.Context, bool) error) {
	var changes sync.Mutex
	update := func(ctx context.Context, mutate func(*config.Config)) error {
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
		mutate(&configuration)
		return config.Save(path, configuration)
	}
	saveMode := func(ctx context.Context, mode string) error {
		return update(ctx, func(c *config.Config) { c.Messages.DeliveryMode = mode })
	}
	saveCautious := func(ctx context.Context, enabled bool) error {
		return update(ctx, func(c *config.Config) {
			c.Safety.Cautious, c.Safety.MailboxOnly = enabled, enabled
			if enabled {
				c.Messages.DeliveryMode = "beacon"
			}
		})
	}
	return saveMode, saveCautious
}
