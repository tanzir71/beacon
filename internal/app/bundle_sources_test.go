package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tanzir71/beacon/internal/sites/scanner"
)

func TestBundleSourcePolicyKeepsCollectionsDistinctFromSiteTrees(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateBundleSourceConfiguration(filepath.Join(cwd, ".beacon-offline"), scanner.Options{Roots: []string{"."}}); err != nil {
		t.Fatal("relative collection changed scanner semantics", err)
	}
	root := t.TempDir()
	private := filepath.Join(root, ".beacon-offline")
	if err := ValidateBundleSourceConfiguration(private, scanner.Options{Roots: []string{root}}); err != nil {
		t.Fatal("a collection is not itself a site", err)
	}
	for _, options := range []scanner.Options{
		{Registered: []string{root}},
		{Registered: []string{filepath.Join(private, "cache")}},
		{Roots: []string{private}},
	} {
		if err := ValidateBundleSourceConfiguration(private, options); err == nil {
			t.Fatal("private state overlaps a configured source", options)
		}
	}
	if err := ValidateBundleSourceConfiguration(filepath.Join(root, "future-site", ".beacon-offline"), scanner.Options{Roots: []string{root}}); err == nil {
		t.Fatal("missing site child hid a private directory")
	}
	if _, err := os.Lstat(private); !os.IsNotExist(err) {
		t.Fatal("source validation wrote a directory", err)
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Skipf("directory symlink unavailable: %v", err)
	}
	if err := ValidateBundleSourceConfiguration(private, scanner.Options{Registered: []string{alias}}); err == nil {
		t.Fatal("source alias escaped private-state protection")
	}
	if err := ValidateBundleSourceConfiguration(private, scanner.Options{Roots: []string{alias}}); err != nil {
		t.Fatal("alias changed collection semantics", err)
	}
}
