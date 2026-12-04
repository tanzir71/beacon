package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	appcore "github.com/tanzir71/beacon/internal/app"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/router"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

type pathApplication struct {
	URL, State, Config, Token string
	Stop                      func()          `json:"-"`
	Finished                  <-chan struct{} `json:"-"`
}

// Use the real command-owned application, saved operator credential, config
// watcher and Links restart path; there are no replacement product callbacks.
func startPathApplication(t *testing.T, routerFactories ...router.Factory) pathApplication {
	t.Helper()
	return startPathApplicationIn(t, t.TempDir(), routerFactories...)
}

func startPathApplicationIn(t *testing.T, directory string, routerFactories ...router.Factory) pathApplication {
	t.Helper()
	return startPathApplicationConfigured(t, directory, nil, routerFactories...)
}

func startPathApplicationConfigured(t *testing.T, directory string, configure func(*config.Config), routerFactories ...router.Factory) pathApplication {
	return startPathApplicationProfile(t, directory, configure, false, routerFactories...)
}

func startPathApplicationProfile(t *testing.T, directory string, configure func(*config.Config), freshDefaults bool, routerFactories ...router.Factory) pathApplication {
	t.Helper()
	configuration := config.Default()
	configuration.People.DisplayName = "Network fixture"
	configuration.Discovery.Tailscale = false
	configuration.Discovery.MDNS = false
	if configure != nil {
		configure(&configuration)
	}
	configPath, statePath := filepath.Join(directory, "config.toml"), filepath.Join(directory, "state.json")
	if err := config.Save(configPath, configuration); err != nil {
		t.Fatal(err)
	}
	if !freshDefaults {
		disableFixtureBundledDefaults(t, directory, configuration)
	}
	ctx, cancel := context.WithCancel(t.Context())
	var stdout, stderr lockedBuffer
	ready, done := make(chan string, 1), make(chan int, 1)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		done <- serveCommandContextWithReady(ctx, []string{"--config", configPath, "--state", statePath, "--listen", "0.0.0.0:0"}, &stdout, &stderr, "", func(address string) { ready <- address }, nil, nil, routerFactories...)
	}()
	var stopOnce sync.Once
	stop := func() {
		stopOnce.Do(func() {
			cancel()
			select {
			case code := <-done:
				if code != 0 {
					t.Errorf("network fixture exit %d: %s", code, stderr.String())
				}
			case <-time.After(10 * time.Second):
				t.Error("network application did not join")
			}
		})
	}
	t.Cleanup(stop)
	var address string
	select {
	case address = <-ready:
	case <-time.After(15 * time.Second):
		t.Fatal("network application did not start", stderr.String())
	}
	api, err := newLocalAPI(statePath)
	if err != nil {
		t.Fatal(err)
	}
	defer api.client.CloseIdleConnections()
	return pathApplication{address, statePath, configPath, api.operator, stop, finished}
}

func TestDeliveryModeChangesReachRealWatcherAndTransport(t *testing.T) {
	application := startPathApplication(t)
	api, err := newLocalAPI(application.State)
	if err != nil {
		t.Fatal(err)
	}
	defer api.client.CloseIdleConnections()
	read := func() dashboard.DeliveryPaths {
		t.Helper()
		var paths dashboard.DeliveryPaths
		if err := api.get(t.Context(), "/_beacon/api/network/paths", &paths); err != nil {
			t.Fatal(err)
		}
		return paths
	}
	readyDeadline := time.Now().Add(5 * time.Second)
	for !read().LAN.Running {
		if time.Now().After(readyDeadline) {
			t.Fatal("LAN transport did not become ready")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if paths := read(); paths.Policy.Mode != "automatic" || !paths.LAN.Allowed || !paths.LAN.Running || !paths.Internet.Supported || !paths.Internet.Allowed || paths.Internet.Running || paths.Internet.Connections != 0 {
		t.Fatal("initial runtime path facts", paths)
	}
	var before map[string]appcore.Status
	if err := api.get(t.Context(), "/_beacon/api/services", &before); err != nil || before["links"].Starts == 0 {
		t.Fatal("Links lifecycle evidence missing", before, err)
	}
	for _, mode := range []string{"internet", "beacon", "automatic"} {
		// Each CLI invocation obtains a fresh token after UI publication.
		api.token = ""
		if err := api.post(t.Context(), "/_beacon/api/network/paths", map[string]string{"mode": mode}); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(5 * time.Second)
		for {
			paths := read()
			if paths.Policy.Mode == mode && paths.LAN.Running == (mode != "internet") && paths.LAN.Allowed == (mode != "internet") {
				break
			}
			if time.Now().After(deadline) {
				var lifecycle json.RawMessage
				statusErr := api.get(t.Context(), "/_beacon/api/services", &lifecycle)
				t.Fatal("saved mode did not reach active transport", paths, "lifecycle", string(lifecycle), "status error", statusErr)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	var after map[string]appcore.Status
	if err := api.get(t.Context(), "/_beacon/api/services", &after); err != nil || after["links"].Starts != before["links"].Starts {
		t.Fatal("delivery change restarted Links and discarded its live authority", before, after, err)
	}
	// A loopback browser still needs its OS-local operator capability.
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, application.URL+"/_beacon/api/network/paths", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatal("network mutation bypassed operator boundary", response.StatusCode)
	}
}

func TestNetworkBrowserApplicationFixture(t *testing.T) {
	directory := os.Getenv("BEACON_NETWORK_BROWSER_DIRECTORY")
	if directory == "" {
		t.Skip("requires an owned browser coordination directory")
	}
	control, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = control.Close() }()
	var routerFactories []router.Factory
	if os.Getenv("BEACON_ROUTER_SMOKE") == "1" {
		track := &routerCommandSmokeTracker{}
		routerFactories = append(routerFactories, track.discover)
	}
	configure := func(value *config.Config) {
		if os.Getenv("BEACON_NETWORK_BROWSER_CAUTIOUS") == "1" {
			value.Messages.DeliveryMode = "beacon"
			value.Safety.Cautious = true
			value.Safety.MailboxOnly = true
		}
	}
	application := startPathApplicationConfigured(t, t.TempDir(), configure, routerFactories...)
	other, err := identity.Open(filepath.Join(t.TempDir(), "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string]string{"url": application.URL, "token": application.Token, "state": application.State, "config": application.Config, "recipient": other.NostrPublicKey().Hex()})
	if err != nil {
		t.Fatal(err)
	}
	if err := control.WriteFile("session.tmp", data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := control.Rename("session.tmp", "session.json"); err != nil {
		t.Fatal(err)
	}
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.NewTimer(100 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case <-deadline.C:
			t.Fatal("network browser did not request shutdown")
		case <-ticker.C:
			if _, err := control.Stat("stop"); err == nil {
				return
			}
			if _, err := control.Stat("cautious"); err == nil {
				configuration, err := config.Load(application.Config)
				if err != nil {
					t.Fatal(err)
				}
				configuration.Messages.DeliveryMode = "beacon"
				configuration.Safety.Cautious = true
				configuration.Safety.MailboxOnly = true
				if err := config.Save(application.Config, configuration); err != nil {
					t.Fatal(err)
				}
				if err := control.Remove("cautious"); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}
