package app

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/sites/scanner"
	beaconr "github.com/tanzir71/beacon/internal/sites/server"
)

func TestApplicationContainsBadSitesAndUnavailableRegistration(t *testing.T) {
	root, registrationRoot := t.TempDir(), t.TempDir()
	writeSite := func(parent, name string) string {
		t.Helper()
		site := filepath.Join(parent, name)
		if err := os.Mkdir(site, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(site, "index.html"), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
		return site
	}
	writeSite(root, "healthy")
	broken := writeSite(root, "broken")
	packageFile := filepath.Join(broken, "package.json")
	badPackage := []byte(`{"scripts":`)
	if err := os.WriteFile(packageFile, badPackage, 0600); err != nil {
		t.Fatal(err)
	}
	manifestSite := writeSite(root, "unreadable")
	manifestDirectory := filepath.Join(manifestSite, "beacon.json")
	if err := os.Mkdir(manifestDirectory, 0700); err != nil {
		t.Fatal(err)
	}
	rootFile := filepath.Join(t.TempDir(), "unavailable-root")
	if err := os.WriteFile(rootFile, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	registered := filepath.Join(registrationRoot, "registered")
	runtime, err := NewRuntime(RuntimeOptions{Sites: func(context.Context) (SitesResources, error) {
		return SitesResources{Options: beaconr.Options{Scanner: scanner.Options{
			Roots: []string{rootFile, root}, Registered: []string{registered},
		}}}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := runtime.Close(); err != nil {
			t.Error(err)
		}
	})
	waitFor(t, runtime.StartupReady)
	assertSites := func(want ...string) {
		t.Helper()
		waitFor(t, func() bool {
			entries := runtimeEntries(t, runtime)
			if len(entries) != len(want) {
				return false
			}
			for _, slug := range want {
				found := false
				for _, entry := range entries {
					found = found || entry.Slug == slug
				}
				if !found {
					return false
				}
				response := runtimeRequest(runtime, "/"+slug+"/")
				if response.Code != http.StatusOK || response.Body.String() != slug {
					return false
				}
			}
			return true
		})
		if state := runtime.Services().Snapshot()["sites"]; state.Failures != 0 || state.State != "running" {
			t.Fatalf("ordinary site input failure restarted Sites: %+v", state)
		}
	}
	assertSites("healthy")
	for _, slug := range []string{"broken", "unreadable", "registered"} {
		if response := runtimeRequest(runtime, "/"+slug+"/"); response.Code != http.StatusNotFound {
			t.Fatalf("uninspected site %s was exposed: %d", slug, response.Code)
		}
	}
	if result := runtime.Scan(); len(result.Warnings) != 4 {
		t.Fatalf("isolated input diagnostics lost: %+v", result)
	}
	if response := runtimeRequest(runtime, "/_beacon/api/status"); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "broken") || !strings.Contains(response.Body.String(), "registered") {
		t.Fatalf("operator API omitted broken input: %d %s", response.Code, response.Body.String())
	}
	source, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = source.Close() }()
	if content, err := source.ReadFile("broken/package.json"); err != nil || string(content) != string(badPackage) {
		t.Fatalf("scanner modified broken input: %q %v", content, err)
	}
	// These mutations represent the owner repairing input, never runtime writes.
	if err := os.Remove(packageFile); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(manifestDirectory); err != nil {
		t.Fatal(err)
	}
	writeSite(registrationRoot, "registered")
	if err := runtime.Reconcile(); err != nil {
		t.Fatal(err)
	}
	assertSites("healthy", "broken", "unreadable", "registered")
	// A later bad update withdraws only that site, including its previous route.
	if err := os.WriteFile(packageFile, badPackage, 0600); err != nil {
		t.Fatal(err)
	}
	writeSite(root, "new-site")
	if err := runtime.Reconcile(); err != nil {
		t.Fatal(err)
	}
	assertSites("healthy", "unreadable", "registered", "new-site")
	if response := runtimeRequest(runtime, "/broken/"); response.Code != http.StatusNotFound {
		t.Fatalf("failed update retained a stale route: %d", response.Code)
	}
}
