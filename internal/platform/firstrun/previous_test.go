package firstrun

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pelletier/go-toml/v2"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/platform/statepaths"
	"github.com/tanzir71/beacon/internal/sites/scanner"
)

func previousFixture(t *testing.T, directory string) (string, []byte, string, string) {
	t.Helper()
	collection, site := filepath.Join(directory, "existing collection"), filepath.Join(directory, "one site")
	for _, path := range []string{collection, site} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(site, "index.html"), []byte("<h1>Existing site stays untouched</h1>"), 0600); err != nil {
		t.Fatal(err)
	}
	wire, err := toml.Marshal(map[string]any{
		"server":    map[string]any{"apps_roots": []string{collection}, "registered_apps": []string{site, filepath.Join(directory, "missing")}, "bind": "127.0.0.1", "http_port": 8123, "https_port": 8443, "app_port_range": []int{9000, 9099}},
		"dashboard": map[string]any{"title": "Dropserve", "theme": "dark", "pin_to_root": "landing"},
		"discovery": map[string]any{"mdns": false, "mdns_name": "dropserve", "tailscale": false},
		"security":  map[string]any{"pin_enabled": true, "pin_hash": strings.Repeat("a", 64)},
		"runtimes":  map[string]any{"php_version": "8.3", "lazy_start": "never"},
		"updates":   map[string]any{"check": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "settings", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, wire, 0600); err != nil {
		t.Fatal(err)
	}
	return path, wire, collection, site
}

func TestPreviousSettingsImportSmoke(t *testing.T) {
	source, wire, collection, site := previousFixture(t, t.TempDir())
	options := testOptions(t)
	options.PreviousConfigPath = source
	opened := make(chan string, 1)
	options.OpenBrowser = func(address string) error { opened <- address; return nil }
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := Run(ctx, options); done <- err }()
	defer func() {
		cancel()
		select {
		case err := <-done:
			if err != nil && !errors.Is(err, context.Canceled) {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("setup import owner did not join")
		}
	}()
	var address string
	select {
	case address = <-opened:
	case <-time.After(5 * time.Second):
		t.Fatal("setup did not start")
	}
	client := &http.Client{Timeout: 5 * time.Second}
	defer client.CloseIdleConnections()
	form := url.Values{"display_name": {"Import owner"}, "previous_config": {source}}
	post := func(action string) (int, string) {
		t.Helper()
		request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, address+action+"?lang=en&theme=light", strings.NewReader(form.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Origin", testSetupOrigin(address))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()
		data, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		return response.StatusCode, string(data)
	}
	status, page := post("review-import")
	if status != 200 || !strings.Contains(page, `id="import-review"`) || strings.Contains(page, strings.Repeat("a", 64)) || regexp.MustCompile(`<input[^>]*\schecked(?:[ >])`).MatchString(page) {
		t.Fatal("review disclosed PIN hash, selected choices or failed", status)
	}
	for _, path := range []string{options.StatePath, options.ConfigPath, filepath.Join(filepath.Dir(options.StatePath), "identity.key")} {
		assertAbsent(t, path)
	}
	tokenPattern := regexp.MustCompile(`name="import_token" value="([A-Za-z0-9]+)"`)
	match := tokenPattern.FindStringSubmatch(page)
	if len(match) != 2 {
		t.Fatal("no private import token")
	}
	form.Set("import_token", match[1])
	form["import_folder"] = []string{"0", "1"}
	for _, field := range []string{"import_appearance", "import_sites", "import_discovery", "import_access", "import_updates"} {
		form.Set(field, "on")
	}
	// Source changes are refused before an identity, config or state is created.
	wire = append(wire, []byte("\n# changed after review\n")...)
	if err := os.WriteFile(source, wire, 0600); err != nil {
		t.Fatal(err)
	}
	if status, _ := post("start"); status != 400 {
		t.Fatal("changed source was accepted", status)
	}
	assertAbsent(t, options.ConfigPath)
	assertAbsent(t, options.StatePath)
	assertAbsent(t, filepath.Dir(options.StatePath))
	status, page = post("review-import")
	if status != 200 {
		t.Fatal("review retry", status)
	}
	match = tokenPattern.FindStringSubmatch(page)
	if len(match) != 2 {
		t.Fatal("no replacement token")
	}
	form.Set("import_token", match[1])
	before, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	if status, _ := post("start"); status != 200 {
		t.Fatal("import completion", status)
	}
	saved, err := config.Load(options.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if saved.People.DisplayName != "Import owner" || saved.People.Language != "en" || saved.Dashboard.Theme != "dark" || saved.Dashboard.Title != "Beacon" || saved.Discovery.MDNSName != "beacon" {
		t.Fatal("profile, imported appearance or product isolation lost")
	}
	if len(saved.Server.AppsRoots) != 1 || saved.Server.AppsRoots[0] != collection || len(saved.Server.RegisteredApps) != 1 || saved.Server.RegisteredApps[0] != site {
		t.Fatal("selected collection/site references not imported")
	}
	if saved.Server.HTTPPort != 0 || saved.Server.HTTPSPort != 0 || saved.Server.Bind != "0.0.0.0" || saved.Runtimes.LazyStart != "never" || saved.Dashboard.PinToRoot != "landing" || saved.Discovery.MDNS || saved.Discovery.Tailscale || !saved.Security.PINEnabled || !saved.Updates.Check {
		t.Fatal("selection or separate listener defaults lost")
	}
	scanned, err := scanner.Scan(scanner.Options{Roots: saved.Server.AppsRoots, Registered: saved.Server.RegisteredApps})
	if err != nil || len(scanned.Apps) != 1 || len(scanned.Warnings) != 0 {
		t.Fatal("imported references did not reach the actual read-only scanner", err)
	}
	after, err := os.ReadFile(source)
	if err != nil || !bytes.Equal(after, wire) {
		t.Fatal("source settings were changed", err)
	}
	info, err := os.Stat(source)
	if err != nil || !info.ModTime().Equal(before.ModTime()) {
		t.Fatal("source settings timestamp changed", err)
	}
	siteBytes, err := os.ReadFile(filepath.Join(site, "index.html"))
	if err != nil || string(siteBytes) != "<h1>Existing site stays untouched</h1>" {
		t.Fatal("source site changed", err)
	}
	entries, err := os.ReadDir(site)
	if err != nil || len(entries) != 1 {
		t.Fatal("setup wrote inside source site", err)
	}
	// Explicit listener import remains available, but never carries product IDs.
	plan, err := reviewPrevious(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}
	selected := previousSelection{Plan: plan, Network: true}
	network := config.Default()
	selected.apply(&network)
	if network.Server.HTTPPort != 8123 || network.Server.HTTPSPort != 8443 || network.Server.AppPortRange[0] != 9000 || network.Discovery.MDNSName != "beacon" || network.Dashboard.Title != "Beacon" {
		t.Fatal("explicit port selection or product isolation")
	}
	// Even hidden managed state inside a source is refused before any writes.
	unsafe := testOptions(t)
	unsafe.StatePath = filepath.Join(site, ".beacon", "state.json")
	if _, err := completeWithPreferences(t.Context(), unsafe, "Owner", "", false, setupPreferences{Previous: &selected}); !errors.Is(err, errPreviousBoundary) {
		t.Fatal("source/output overlap accepted", err)
	}
	assertAbsent(t, unsafe.StatePath)
	assertAbsent(t, filepath.Dir(unsafe.StatePath))
	assertAbsent(t, unsafe.ConfigPath)
	sharedParent := testOptions(t)
	sharedParent.ConfigPath = filepath.Join(filepath.Dir(filepath.Dir(source)), "beacon-config.toml")
	if err := selected.validate(t.Context(), sharedParent); err != nil {
		t.Fatal("an independent config file sharing a higher parent was refused", err)
	}
	preconfigured := testOptions(t)
	preconfigured.StatePath = filepath.Join(site, ".new-managed", "state.json")
	unsafeConfig := config.Default()
	unsafeConfig.Server.RegisteredApps = []string{site}
	if err := config.Save(preconfigured.ConfigPath, unsafeConfig); err != nil {
		t.Fatal(err)
	}
	if _, err := complete(t.Context(), preconfigured, "Owner", "", false); !errors.Is(err, statepaths.ErrSource) {
		t.Fatal("existing source config allowed a managed lock inside a site", err)
	}
	assertAbsent(t, filepath.Dir(preconfigured.StatePath))
}
