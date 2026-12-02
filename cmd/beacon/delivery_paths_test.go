package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	application "github.com/tanzir71/beacon/internal/app"
	"github.com/tanzir71/beacon/internal/app/delivery"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	beaconr "github.com/tanzir71/beacon/internal/sites/server"
	"github.com/tanzir71/beacon/internal/ui"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

func TestNetworkPathsCommandReadsActualPathOwner(t *testing.T) {
	want := dashboard.DeliveryPaths{Policy: delivery.Policy{Mode: "beacon", MailboxOnly: true}, LAN: dashboard.PathState{Supported: true}}
	handler, err := dashboard.NewWithOptions(nil, dashboard.Options{DeliveryPaths: func(context.Context) (dashboard.DeliveryPaths, error) { return want, nil }})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	defer server.Close()
	var stdout, stderr bytes.Buffer
	if code := areaCommand("network", []string{"paths", "--state", areaTestState(t, server)}, &stdout, &stderr); code != 0 {
		t.Fatal(code, stderr.String())
	}
	var got dashboard.DeliveryPaths
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil || got != want {
		t.Fatal("CLI changed machine path facts", stdout.String(), err)
	}
}

func TestDeliveryPolicyAppliesWhileSitesIsStopped(t *testing.T) {
	var live atomic.Pointer[config.Config]
	initial := config.Default()
	live.Store(&initial)
	peers, cleanup, err := newPeerRuntime(t.TempDir(), true, func() config.Config { return *live.Load() })
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	root := t.TempDir()
	runtime, err := application.NewRuntime(application.RuntimeOptions{
		Sites: func(context.Context) (application.SitesResources, error) {
			return application.SitesResources{Options: beaconr.Options{Scanner: scanner.Options{Roots: []string{root}}}}, nil
		},
		Links: application.ServiceFunc(peers.runLinks), Events: peers.events,
		UI: ui.ServiceOptions{Dashboard: func() dashboard.Options { return dashboard.Options{DeliveryPaths: peers.deliveryPaths} }},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if err := runtime.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := runtime.Close(); err != nil {
			t.Error(err)
		}
	}()
	waitMessaging(ctx, t, func() bool { return runtime.StartupReady() && peers.links.Ready() && peers.events.Ready() })
	if err := runtime.Services().Stop("sites"); err != nil {
		t.Fatal(err)
	}
	updated := initial
	updated.Messages.DeliveryMode = "internet"
	if err := applyDeliveryConfiguration(&live, updated, func() error { return runtime.Services().Restart("links") }); err != nil {
		t.Fatal(err)
	}
	if err := runtime.UpdateConfiguration(scanner.Options{Roots: []string{root}}, "", "auto", "", 7400, 7999); err == nil {
		t.Fatal("stopped Sites unexpectedly accepted reconfiguration")
	}
	deadline := time.Now().Add(5 * time.Second)
	for !peers.links.Ready() {
		if time.Now().After(deadline) {
			t.Fatal("stopped Sites prevented Internet peer transport restart")
		}
		time.Sleep(time.Millisecond)
	}
	paths, err := peers.deliveryPaths(ctx)
	if err != nil || paths.Policy.Mode != "internet" || paths.LAN.Allowed || paths.LAN.Running || !peers.links.Ready() || !peers.events.Ready() || runtime.Services().Snapshot()["ui"].State != "running" {
		t.Fatal("delivery policy depended on Sites", paths, err)
	}
	response := httptest.NewRecorder()
	runtime.Handler().ServeHTTP(response, httptest.NewRequestWithContext(ctx, "GET", "/_beacon/api/network/paths", nil))
	if response.Code != 200 {
		t.Fatal("UI could not answer path requests with Sites stopped", response.Code)
	}
}

func TestDeliveryModeSaverPreservesOtherSettingsAndCautiousGuard(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	configuration := config.Default()
	configuration.People.DisplayName = "raw %v {0}"
	if err := config.Save(path, configuration); err != nil {
		t.Fatal(err)
	}
	save := deliveryModeSaver(path)
	if err := save(t.Context(), "internet"); err != nil {
		t.Fatal(err)
	}
	updated, err := config.Load(path)
	if err != nil || updated.People != configuration.People || updated.Messages.DeliveryMode != "internet" {
		t.Fatal("mode save changed unrelated profile", err)
	}
	updated.Messages.DeliveryMode = "beacon"
	updated.Safety.Cautious = true
	updated.Safety.MailboxOnly = true
	if err := config.Save(path, updated); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path) // #nosec G304 -- owned mode-saver fixture.
	if err != nil {
		t.Fatal(err)
	}
	if err := save(t.Context(), "internet"); err == nil {
		t.Fatal("cautious mode permitted Internet-only delivery")
	}
	after, err := os.ReadFile(path) // #nosec G304 -- same owned fixture, checking rejection is nonmutating.
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("rejected mode changed saved bytes", err)
	}
}
