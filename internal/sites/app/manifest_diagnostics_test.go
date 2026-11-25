package app

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestManifestDiagnosticsKeepCompatibilityInputsReadOnly(t *testing.T) {
	for _, tc := range []struct{ name, file string }{{"canonical", "beacon.json"}, {"legacy", "dropserve.json"}} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, tc.file)
			original := []byte(`{"name":`)
			if err := os.WriteFile(path, original, 0600); err != nil {
				t.Fatal(err)
			}
			before, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			result, err := Detect(root)
			if err != nil || result.Kind != KindStatic || len(result.Warnings) != 1 || result.Warnings[0].Code != "manifest_parse" {
				t.Fatalf("malformed optional manifest did not preserve detection: %+v %v", result, err)
			}
			if message := result.Warnings[0].Message; strings.Contains(strings.ToLower(message), "dropserve") || !strings.Contains(strings.ToLower(message), "site manifest") {
				t.Fatalf("manifest warning is not product copy: %s", message)
			}
			after, err := os.Stat(path)
			if err != nil || !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
				t.Fatal("manifest metadata changed", err)
			}
			content, err := os.ReadFile(path) // #nosec G304 -- test-owned canonical/compatibility manifest.
			if err != nil || !bytes.Equal(content, original) {
				t.Fatal("manifest content changed", err)
			}
			entries, err := os.ReadDir(root)
			if err != nil || len(entries) != 1 || entries[0].Name() != tc.file {
				t.Fatal("detection created or renamed site files", entries, err)
			}
		})
	}
}

func TestManifestReadErrorsRetainCauseWithoutLegacyProductCopy(t *testing.T) {
	for _, tc := range []struct{ name, file string }{{"canonical", "beacon.json"}, {"legacy", "dropserve.json"}} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, tc.file)
			if err := os.Mkdir(path, 0700); err != nil {
				t.Fatal(err)
			}
			_, readErr := os.ReadFile(path) // #nosec G304 -- intentional unreadable directory fixture, not a product write.
			var filesystemError *os.PathError
			if !errors.As(readErr, &filesystemError) {
				t.Fatalf("fixture did not produce a filesystem read error: %v", readErr)
			}
			_, err := Detect(root)
			if err == nil || !errors.Is(err, filesystemError.Err) {
				t.Fatalf("manifest error lost its filesystem cause: %v", err)
			}
			if strings.Contains(strings.ToLower(err.Error()), "dropserve") || !strings.Contains(err.Error(), strconv.Quote(root)) || !strings.Contains(err.Error(), "site manifest") {
				t.Fatalf("manifest error did not identify the site using product copy: %v", err)
			}
		})
	}
}
