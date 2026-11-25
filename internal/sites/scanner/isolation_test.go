package scanner_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/sites/scanner"
)

func TestScanContainsSiteDetectionFailures(t *testing.T) {
	for _, input := range []string{"beacon.json", "Procfile", "package.json"} {
		t.Run(input, func(t *testing.T) {
			brokenRoot, healthyRoot := t.TempDir(), t.TempDir()
			broken := scanFixture(t, brokenRoot, "notes")
			healthy := scanFixture(t, healthyRoot, "notes")
			inputPath := filepath.Join(broken, input)
			if input == "package.json" {
				if err := os.WriteFile(inputPath, []byte(`{"scripts":`), 0600); err != nil {
					t.Fatal(err)
				}
			} else if err := os.Mkdir(inputPath, 0700); err != nil {
				t.Fatal(err)
			}
			options := scanner.Options{Roots: []string{brokenRoot, healthyRoot}}
			result, err := scanner.Scan(options)
			if err != nil {
				t.Fatalf("one detection failure aborted healthy sites: %v", err)
			}
			if len(result.Apps) != 1 || result.Apps[0].Path != healthy || result.Apps[0].Slug != "notes" {
				t.Fatalf("failed site mounted or reserved the healthy address: %+v", result.Apps)
			}
			if len(result.Warnings) != 1 || result.Warnings[0].Code != "site_unavailable" || result.Warnings[0].Path != broken || !strings.Contains(result.Warnings[0].Message, "notes") {
				t.Fatalf("missing isolated diagnostic: %+v", result.Warnings)
			}
			if err := os.Remove(inputPath); err != nil {
				t.Fatal(err)
			}
			result, err = scanner.Scan(options)
			if err != nil || len(result.Apps) != 2 || result.Apps[0].Path != broken || result.Apps[0].Slug != "notes" || result.Apps[1].Slug != "notes-2" {
				t.Fatalf("fixed site did not return using ordered collision rules: %+v, %v", result, err)
			}
		})
	}
}

func TestScanContainsUnavailableInputsAndRestoresRegistration(t *testing.T) {
	root, registrationRoot := t.TempDir(), t.TempDir()
	healthy := scanFixture(t, root, "healthy")
	missing := filepath.Join(registrationRoot, "registered")
	rootFile := filepath.Join(t.TempDir(), "unavailable-root")
	if err := os.WriteFile(rootFile, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	options := scanner.Options{Roots: []string{rootFile, root}, Registered: []string{missing}}
	result, err := scanner.Scan(options)
	if err != nil {
		t.Fatalf("unavailable input aborted healthy sites: %v", err)
	}
	if len(result.Apps) != 1 || result.Apps[0].Path != healthy {
		t.Fatalf("healthy site lost: %+v", result.Apps)
	}
	if len(result.Warnings) != 2 || result.Warnings[0].Code != "root_unavailable" || result.Warnings[0].Path != rootFile || result.Warnings[1].Code != "registered_unavailable" || result.Warnings[1].Path != missing {
		t.Fatalf("unavailable inputs lack separate diagnostics: %+v", result.Warnings)
	}
	scanFixture(t, registrationRoot, "registered")
	result, err = scanner.Scan(options)
	if err != nil || len(result.Apps) != 2 || result.Apps[1].Path != missing || len(result.Warnings) != 1 {
		t.Fatalf("restored registration did not return: %+v, %v", result, err)
	}
	if len(options.Registered) != 1 || options.Registered[0] != missing {
		t.Fatalf("scan changed registration: %+v", options)
	}
}

func scanFixture(t *testing.T, root, name string) string {
	t.Helper()
	site := filepath.Join(root, name)
	if err := os.Mkdir(site, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(site, "index.html"), []byte(name), 0600); err != nil {
		t.Fatal(err)
	}
	return site
}
