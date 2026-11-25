package server_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/sites/indexer"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	beaconr "github.com/tanzir71/beacon/internal/sites/server"
)

func TestHotConfigurationRebuildsAppsAndKeepsLastGoodSnapshot(t *testing.T) {
	firstRoot := t.TempDir()
	secondRoot := t.TempDir()
	writeReloadApp(t, firstRoot, "first", "first app")
	writeReloadApp(t, secondRoot, "second", "second app")
	server, err := beaconr.NewWithOptions(beaconr.Options{Scanner: scanner.Options{Roots: []string{firstRoot}}, DashboardTitle: "Before"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })

	if err := server.UpdateConfiguration(scanner.Options{Roots: []string{secondRoot}}, "After", "dark", "second", 7500, 7600); err != nil {
		t.Fatalf("apply valid hot config: %v", err)
	}
	assertReloadBody(t, server, "/", "second app")
	assertReloadBody(t, server, "/_beacon/", "<title>After</title>")
	entries := reloadEntries(t, server)
	if len(entries) != 1 || entries[0].Slug != "second" {
		t.Fatalf("hot-reloaded entries = %#v", entries)
	}

	missingRegisteredApp := filepath.Join(t.TempDir(), "missing-app")
	if err := server.UpdateConfiguration(scanner.Options{Registered: []string{missingRegisteredApp}}, "Broken", "light", "", 7700, 7800); err == nil {
		t.Fatal("invalid hot config unexpectedly succeeded")
	}
	assertReloadBody(t, server, "/", "second app")
	assertReloadBody(t, server, "/_beacon/", "<title>After</title>")
}

func TestHotConfigurationKeepsExistingUnavailableRegistrationIsolated(t *testing.T) {
	root, replacementRoot, registeredRoot := t.TempDir(), t.TempDir(), t.TempDir()
	writeReloadApp(t, root, "first", "first app")
	writeReloadApp(t, replacementRoot, "second", "second app")
	writeReloadApp(t, registeredRoot, "registered", "registered app")
	registered := filepath.Join(registeredRoot, "registered")
	server, err := beaconr.New(scanner.Options{Roots: []string{root}, Registered: []string{registered}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	if err := os.Remove(filepath.Join(registered, "index.html")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(registered); err != nil {
		t.Fatal(err)
	}
	if err := server.UpdateConfiguration(scanner.Options{Roots: []string{replacementRoot}, Registered: []string{registered}}, "After", "dark", "", 7500, 7600); err != nil {
		t.Fatalf("existing unavailable registration blocked healthy configuration: %v", err)
	}
	assertReloadBody(t, server, "/second/", "second app")
	assertReloadBody(t, server, "/_beacon/", "<title>After</title>")
	if entries := reloadEntries(t, server); len(entries) != 1 || entries[0].Slug != "second" {
		t.Fatalf("unavailable registration claimed availability: %+v", entries)
	}
	writeReloadApp(t, registeredRoot, "registered", "registered app")
	if err := server.Reconcile(); err != nil {
		t.Fatal(err)
	}
	assertReloadBody(t, server, "/registered/", "registered app")
}

func TestHotConfigurationRejectsNewUninspectableRegistration(t *testing.T) {
	for _, input := range []string{"beacon.json", "package.json"} {
		t.Run(input, func(t *testing.T) {
			root, registeredRoot := t.TempDir(), t.TempDir()
			writeReloadApp(t, root, "healthy", "healthy app")
			writeReloadApp(t, registeredRoot, "broken", "must stay unavailable")
			registered := filepath.Join(registeredRoot, "broken")
			if input == "package.json" {
				if err := os.WriteFile(filepath.Join(registered, input), []byte(`{"scripts":`), 0600); err != nil {
					t.Fatal(err)
				}
			} else if err := os.Mkdir(filepath.Join(registered, input), 0700); err != nil {
				t.Fatal(err)
			}
			server, err := beaconr.NewWithOptions(beaconr.Options{Scanner: scanner.Options{Roots: []string{root}}, DashboardTitle: "Before"})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = server.Close() })
			if err := server.UpdateConfiguration(scanner.Options{Registered: []string{registered}}, "Broken", "light", "", 7700, 7800); err == nil {
				t.Fatal("new uninspectable registration replaced the last good configuration")
			}
			assertReloadBody(t, server, "/healthy/", "healthy app")
			assertReloadBody(t, server, "/_beacon/", "<title>Before</title>")
		})
	}
}

func writeReloadApp(t *testing.T, root, name, body string) {
	t.Helper()
	appRoot := filepath.Join(root, name)
	if err := os.Mkdir(appRoot, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appRoot, "index.html"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func assertReloadBody(t *testing.T, server *beaconr.Server, path, want string) {
	t.Helper()
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://beacon.test"+path, nil)
	request.RemoteAddr = "127.0.0.1:5000"
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), want) {
		t.Fatalf("GET %s = %d %q, want %q", path, response.Code, response.Body.String(), want)
	}
}

func reloadEntries(t *testing.T, server *beaconr.Server) []indexer.Entry {
	t.Helper()
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://beacon.test/_beacon/api/apps", nil)
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	var entries []indexer.Entry
	if err := json.Unmarshal(response.Body.Bytes(), &entries); err != nil {
		t.Fatalf("decode entries: %v", err)
	}
	return entries
}
