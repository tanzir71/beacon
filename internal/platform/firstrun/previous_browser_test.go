package firstrun

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/sites/scanner"
)

func TestPreviousImportBrowserFixture(t *testing.T) {
	directory := os.Getenv("BEACON_PREVIOUS_BROWSER_DIRECTORY")
	if directory == "" {
		t.Skip("requires owned browser coordination directory")
	}
	control, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = control.Close() }()
	source, before, collection, _ := previousFixture(t, filepath.Join(directory, "earlier installation"))
	// Exercise production default discovery without inspecting a real user's
	// configuration. This process owns the temporary prior installation.
	configRoot := filepath.Join(directory, "user-config")
	if runtime.GOOS == "windows" {
		t.Setenv("APPDATA", configRoot)
	} else {
		t.Setenv("XDG_CONFIG_HOME", configRoot)
	}
	detected := filepath.Join(configRoot, "Dropserve", "config.toml")
	if err := os.MkdirAll(filepath.Dir(detected), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(source, detected); err != nil {
		t.Fatal(err)
	}
	source = detected
	options := Options{StatePath: filepath.Join(directory, "Beacon", "state", "state.json"), ConfigPath: filepath.Join(directory, "Beacon", "config", "config.toml")}
	publish := func(name string, value any) {
		t.Helper()
		wire, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := control.WriteFile(name+".tmp", wire, 0600); err != nil {
			t.Fatal(err)
		}
		if err := control.Rename(name+".tmp", name+".json"); err != nil {
			t.Fatal(err)
		}
	}
	options.OpenBrowser = func(address string) error {
		publish("session", map[string]string{"url": address, "source": source, "state": options.StatePath, "config": options.ConfigPath, "identity": filepath.Join(filepath.Dir(options.StatePath), "identity.key")})
		return nil
	}
	options.EnableAutostart = func(string) error { return errors.New("browser must not enable autostart") }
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
			return
		}
		t.Fatal(err)
	}
	if !result.Shown || result.AppsRoot != collection || result.DisplayName != "Imported owner" || result.Autostart {
		t.Fatal("setup result did not retain explicit choices")
	}
	saved, err := config.Load(options.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Dashboard.Theme != "dark" || saved.Dashboard.Title != "Beacon" || saved.Discovery.MDNSName != "beacon" || saved.Server.HTTPPort != 0 || saved.Server.HTTPSPort != 0 || saved.Security.PINEnabled || saved.Updates.Check || saved.Discovery.MDNS || saved.Discovery.Tailscale || saved.Runtimes.LazyStart != "never" {
		t.Fatal("reviewed selection or isolated defaults lost")
	}
	scanned, err := scanner.Scan(scanner.Options{Roots: saved.Server.AppsRoots, Registered: saved.Server.RegisteredApps})
	if err != nil || len(scanned.Apps) != 1 {
		t.Fatal("selected sites unavailable after import", err)
	}
	after, err := os.ReadFile(source)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("source settings changed", err)
	}
	publish("completed", map[string]any{"sites": len(scanned.Apps), "theme": saved.Dashboard.Theme, "source_unchanged": true})
	<-ctx.Done()
	if _, err := control.Stat("stop"); err != nil {
		t.Fatal("browser did not join fixture shutdown")
	}
}
