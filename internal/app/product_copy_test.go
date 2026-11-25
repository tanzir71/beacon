package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/sites/indexer"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	beaconr "github.com/tanzir71/beacon/internal/sites/server"
	"github.com/tanzir71/beacon/internal/ui"
)

func TestApplicationKeepsLegacyManifestNamesOutOfOwnedOutput(t *testing.T) {
	for _, tc := range []struct{ name, file string }{{"canonical", "beacon.json"}, {"legacy", "dropserve.json"}} {
		t.Run(tc.name, func(t *testing.T) {
			root, stateRoot := t.TempDir(), t.TempDir()
			site := filepath.Join(root, "notes")
			if err := os.Mkdir(site, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(site, "index.html"), []byte("reachable fallback"), 0600); err != nil {
				t.Fatal(err)
			}
			manifest := filepath.Join(site, tc.file)
			original := []byte(`{"type":"static","index":"missing.html"}`)
			if err := os.WriteFile(manifest, original, 0600); err != nil {
				t.Fatal(err)
			}
			before, err := os.Stat(manifest)
			if err != nil {
				t.Fatal(err)
			}
			indexPath := filepath.Join(stateRoot, "index.json")
			app, err := NewRuntime(RuntimeOptions{
				Sites: func(context.Context) (SitesResources, error) {
					return SitesResources{Options: beaconr.Options{Scanner: scanner.Options{Roots: []string{root}}, IndexPath: indexPath}}, nil
				},
				UI: ui.ServiceOptions{IndexPath: indexPath},
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := app.Start(context.Background()); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := app.Close(); err != nil {
					t.Error(err)
				}
			})
			waitFor(t, app.StartupReady)
			for _, endpoint := range []string{"/_beacon/api/status", "/_beacon/api/apps/notes"} {
				response := runtimeRequest(app, endpoint)
				if response.Code != http.StatusOK || strings.Contains(strings.ToLower(response.Body.String()), "dropserve") {
					t.Fatalf("product API %s retained old copy or failed: %d %s", endpoint, response.Code, response.Body.String())
				}
				var payload struct {
					Warnings []string `json:"warnings"`
				}
				if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil || len(payload.Warnings) != 1 || !strings.Contains(payload.Warnings[0], "missing.html") {
					t.Fatalf("API lost the real manifest warning: %+v %v", payload, err)
				}
			}
			if response := runtimeRequest(app, "/notes/"); response.Code != http.StatusOK || response.Body.String() != "reachable fallback" {
				t.Fatalf("manifest warning broke the site: %d %s", response.Code, response.Body.String())
			}
			entries, err := indexer.Load(indexPath)
			if err != nil || len(entries) != 1 || entries[0].Slug != "notes" {
				t.Fatalf("UI did not persist the real site index: %+v %v", entries, err)
			}
			if err := app.Close(); err != nil {
				t.Fatal(err)
			}
			stateFiles, err := os.OpenRoot(stateRoot)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = stateFiles.Close() }()
			if err := filepath.WalkDir(stateRoot, func(path string, entry fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if entry.IsDir() {
					return nil
				}
				relative, err := filepath.Rel(stateRoot, path)
				if err != nil {
					return err
				}
				file, err := stateFiles.Open(relative)
				if err != nil {
					return err
				}
				data, readErr := io.ReadAll(file)
				closeErr := file.Close()
				if readErr != nil {
					return readErr
				}
				if strings.Contains(strings.ToLower(string(data)), "dropserve") {
					t.Errorf("owned state retained old copy: %s", path)
				}
				return closeErr
			}); err != nil {
				t.Fatal(err)
			}
			after, err := os.ReadFile(manifest) // #nosec G304 -- test-owned read-only compatibility manifest.
			if err != nil || !bytes.Equal(after, original) {
				t.Fatal("application edited the site manifest", err)
			}
			info, err := os.Stat(manifest)
			if err != nil || !os.SameFile(before, info) || !before.ModTime().Equal(info.ModTime()) {
				t.Fatal("application replaced site configuration", err)
			}
			files, err := os.ReadDir(site)
			if err != nil || len(files) != 2 {
				t.Fatal("application wrote into the site", files, err)
			}
		})
	}
}
