package scanner_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/sites/scanner"
)

func TestManifestWarningsIdentifyTheExistingSiteDirectory(t *testing.T) {
	for _, manifest := range []struct{ name, file string }{{"canonical", "beacon.json"}, {"legacy", "dropserve.json"}} {
		for _, issue := range []struct{ name, content, code string }{
			{"parse", `{"name":`, "manifest_parse"},
			{"missing index", `{"type":"static","index":"missing.html"}`, "manifest_index_missing"},
			{"unknown key", `{"type":"static","unexpected":true}`, "manifest_unknown_key"},
		} {
			t.Run(manifest.name+"/"+issue.name, func(t *testing.T) {
				root := t.TempDir()
				site := filepath.Join(root, "notes")
				if err := os.Mkdir(site, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(site, "index.html"), []byte("fallback stays reachable"), 0600); err != nil {
					t.Fatal(err)
				}
				path := filepath.Join(site, manifest.file)
				if err := os.WriteFile(path, []byte(issue.content), 0600); err != nil {
					t.Fatal(err)
				}
				result, err := scanner.Scan(scanner.Options{Roots: []string{root}})
				if err != nil || len(result.Apps) != 1 || result.Apps[0].Index != "index.html" || len(result.Warnings) != 1 || result.Warnings[0].Code != issue.code {
					t.Fatalf("warning changed detection/fallback: %+v %v", result, err)
				}
				warning := result.Warnings[0]
				if warning.Path != site {
					t.Fatalf("warning must identify its existing site directory, got %q", warning.Path)
				}
				if info, err := os.Stat(warning.Path); err != nil || !info.IsDir() {
					t.Fatalf("warning location does not resolve: %v", err)
				}
				encoded, err := json.Marshal(warning)
				if err != nil || strings.Contains(strings.ToLower(string(encoded)), "dropserve") {
					t.Fatalf("written warning retained old product copy: %s %v", encoded, err)
				}
				after, err := os.ReadFile(path) // #nosec G304 -- unchanged test-owned manifest fixture.
				if err != nil || !bytes.Equal(after, []byte(issue.content)) {
					t.Fatal("scanner changed site configuration", err)
				}
			})
		}
	}
}
