package firstrun

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

// Opt-in browser proof uses the real setup handler and private installation
// files. The subsequent dashboard is rendered from the saved preferences.
func TestSetupBrowserFixture(t *testing.T) {
	directory := os.Getenv("BEACON_SETUP_BROWSER_DIRECTORY")
	if directory == "" {
		t.Skip("requires an owned browser coordination directory")
	}
	control, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = control.Close() }()
	publish := func(name string, value any) {
		t.Helper()
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := control.WriteFile(name+".tmp", data, 0600); err != nil {
			t.Fatal(err)
		}
		if err := control.Rename(name+".tmp", name+".json"); err != nil {
			t.Fatal(err)
		}
	}
	options := testOptions(t)
	options.Theme = "auto"
	options.OpenBrowser = func(address string) error {
		publish("session", map[string]string{"url": address, "state": options.StatePath, "config": options.ConfigPath, "identity": filepath.Join(filepath.Dir(options.StatePath), "identity.key")})
		return nil
	}
	options.EnableAutostart = func(string) error { return errors.New("browser fixture must not enable autostart") }
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		ticker := time.NewTicker(20 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if _, err := control.Stat("stop"); err == nil {
					cancel()
					return
				}
			}
		}
	}()
	defer func() { cancel(); <-watchDone }()
	result, err := Run(ctx, options)
	if err != nil {
		if _, stopErr := control.Stat("stop"); stopErr == nil && errors.Is(err, context.Canceled) {
			return // Browser failure is reported by the owning Node process.
		}
		t.Fatal(err)
	}
	if !result.Shown || result.DisplayName != "রাফি <b>" || result.AppsRoot != "" || result.Autostart {
		t.Fatalf("unexpected setup result: %#v", result)
	}
	configuration, err := config.Load(options.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if configuration.People.Language != "bn" || configuration.Dashboard.Theme != "light" {
		t.Fatalf("setup did not persist selected preferences: %#v", configuration.People)
	}
	if _, err := identity.Open(result.IdentityKeyPath); err != nil {
		t.Fatal(err)
	}
	if needed, err := Needed(options.StatePath); err != nil || needed {
		t.Fatalf("completed setup remains needed: %v %v", needed, err)
	}
	handler, err := dashboard.NewWithOptions(nil, dashboard.Options{Language: configuration.People.Language, Theme: configuration.Dashboard.Theme})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	defer server.Close()
	publish("completed", map[string]string{"url": server.URL})
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			if _, err := control.Stat("stop"); err == nil {
				return
			}
			t.Fatal("setup browser did not request shutdown")
		case <-ticker.C:
			if _, err := control.Stat("stop"); err == nil {
				return
			} else if !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
		}
	}
}
