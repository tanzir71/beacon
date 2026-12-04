package main

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/platform/statelock"
	"github.com/tanzir71/beacon/internal/sites/runtimes"
)

func TestReviewedResourceSelectionAndPolicySmoke(t *testing.T) {
	directory := t.TempDir()
	lock, err := statelock.Acquire(directory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lock.Close() })
	configuration := config.Default()
	configuration.Messages.DeliveryMode, configuration.Updates.Check = "internet", true
	var live atomic.Pointer[config.Config]
	live.Store(&configuration)
	owner, cleanup, err := newPeerRuntime(directory, false, func() config.Config { return *live.Load() })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- owner.contacts.Run(ctx) }()
	t.Cleanup(func() {
		owner.closeResourceInvocations()
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(2 * time.Second):
			t.Error("resource contact owner did not join")
		}
	})
	deadline := time.Now().Add(2 * time.Second)
	for !owner.contacts.Ready() {
		if time.Now().After(deadline) {
			t.Fatal("contact owner did not initialize")
		}
		time.Sleep(time.Millisecond)
	}
	select {
	case <-owner.contacts.ResourceSeedUpdates():
	case <-time.After(time.Second):
		t.Fatal("store readiness omitted its bounded source hint")
	}
	pack := runtimes.Pack{Name: "php", Version: "test", OS: "windows", Arch: "amd64", SHA256: strings.Repeat("a", 64)}
	if source, err := owner.runtimeDownloadSource(ctx, pack); err == nil {
		source.Close()
		t.Fatal("missing source acquired a download")
	}
	now := time.Now()
	manifest := addressbook.SeedManifest{Version: 4, ID: "resource-root", Name: "Reviewed root sources", IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix(), Entries: []addressbook.SeedEntry{}, Resources: []addressbook.SeedResource{
		{Purpose: "runtime", Name: pack.Name, Version: pack.Version, OS: pack.OS, Arch: pack.Arch, SHA256: pack.SHA256, URL: "https://downloads.example/php.zip", MaxBytes: 128 << 10},
		{Purpose: "updates", Name: "beacon", URL: "https://updates.example/latest", ReleasePrefix: "https://releases.example/tag/", MaxBytes: 64 << 10},
	}}
	wire, err := addressbook.CreateSeedBundle(ctx, owner.identity, manifest, now)
	if err != nil {
		t.Fatal(err)
	}
	review, err := addressbook.ReviewSeedBundle(wire, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.contacts.ImportSeedBundle(ctx, wire, review.Digest, now); err != nil {
		t.Fatal(err)
	}
	select {
	case <-owner.contacts.ResourceSeedUpdates():
	default:
		t.Fatal("reviewed update-source import omitted its hint")
	}
	source, err := owner.runtimeDownloadSource(ctx, pack)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	if source.URL != manifest.Resources[0].URL || source.Client == nil || source.Check(ctx) != nil {
		t.Fatal("root lost reviewed source binding")
	}
	wrong := pack
	wrong.SHA256 = strings.Repeat("b", 64)
	if value, err := owner.runtimeDownloadSource(ctx, wrong); err == nil {
		value.Close()
		t.Fatal("different pinned bytes acquired an approved source")
	}
	update, err := owner.openReviewedResource(ctx, "updates", func(resource addressbook.SeedResource) bool { return resource.Name == "beacon" })
	if err != nil {
		t.Fatal(err)
	}
	defer update.close()
	disabled := *live.Load()
	disabled.Updates.Check = false
	live.Store(&disabled)
	owner.invalidateResourceInvocations("updates")
	if update.check(ctx) == nil || source.Check(ctx) != nil {
		t.Fatal("update disable revoked the wrong action or retained its grant")
	}
	owner.refreshPaths()
	if source.Check(ctx) == nil {
		t.Fatal("old policy invocation survived refresh")
	}
	fresh, err := owner.runtimeDownloadSource(ctx, pack)
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	if _, err := owner.contacts.SetSeedEnabled(ctx, review.Key, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	if fresh.Check(ctx) == nil {
		t.Fatal("disabled list retained install registration authority")
	}
	paths, err := owner.deliveryPaths(ctx)
	if err != nil || paths.Traffic == nil || paths.Traffic.LimitBytes != 59000 || paths.ResourceLimits == nil || paths.ResourceLimits.ActiveTransfers != 4 || paths.SiteLimits == nil || paths.SiteLimits.ResponseBytes != 64<<20 || paths.SiteLimits.WireBytes != 256<<20 || paths.FileLimits == nil || paths.FileLimits.ResponseBytes != 256<<10 || paths.FileLimits.LifetimeMillis != 30000 || paths.FileLimits.ActiveOwners != paths.SiteLimits.ActiveOwners {
		t.Fatal("live root omitted transfer facts", paths, err)
	}
	if paths.RelayLimits == nil || paths.RelayLimits.BytesPerDirection != 128<<20 || paths.RelayLimits.LifetimeMillis != 120000 || paths.RelayLimits.ActiveOwners != paths.SiteLimits.ActiveOwners {
		t.Fatal("live root omitted finite forwarding limits", paths)
	}
	if snapshot := owner.traffic.Snapshot(); snapshot.PayloadBytes != 0 || snapshot.ActivePayloadBytes != 0 || snapshot.ActiveTransfers != 0 || owner.connections.Snapshot().Total != 0 {
		t.Fatal("approval/selection performed network I/O", snapshot)
	}
}
