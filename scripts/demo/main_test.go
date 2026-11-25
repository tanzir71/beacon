package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGeneratedDemoIsCurrentAndUsesShippedAssets(t *testing.T) {
	if err := generate("../..", true); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"app.js", "app.css", "anek-latin.woff2", "jetbrains-mono.woff2", "beam.svg", "OFL-Anek-Latin.txt", "OFL-JetBrains-Mono.txt"} {
		directory := "../../internal/ui/dashboard/assets"
		if strings.HasSuffix(name, ".woff2") || strings.HasPrefix(name, "OFL-") {
			directory = "../../internal/ui/resources/fonts"
		} else if name == "beam.svg" {
			directory = "../../internal/ui/resources"
		}
		source, err := os.ReadFile(filepath.Join(directory, name)) // #nosec G304 -- fixed asset names in the two bundled resource trees.
		if err != nil {
			t.Fatal(err)
		}
		if name == "app.css" {
			source = bytes.ReplaceAll(source, []byte("/_beacon/"), nil)
		}
		copied, err := os.ReadFile(filepath.Join("../../docs/demo/_beacon", name)) // #nosec G304 -- fixed generated assets.
		if err != nil || !bytes.Equal(source, copied) {
			t.Errorf("demo does not use the shipped %s: %v", name, err)
		}
	}
	index, err := os.ReadFile("../../docs/demo/index.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{"Demo with sample data", `id="demo-notice"`, `src="demo.js"`, `href="_beacon/app.css"`, `src="_beacon/app.js"`, "Content-Security-Policy"} {
		if !strings.Contains(string(index), required) {
			t.Errorf("demo lacks %s", required)
		}
	}
	if bytes.Index(index, []byte(`src="demo.js"`)) > bytes.Index(index, []byte(`src="_beacon/app.js"`)) {
		t.Fatal("the API mock must be installed before the dashboard starts")
	}
}

func TestDemoCheckDetectsStaleOutputsWithoutWriting(t *testing.T) {
	root := t.TempDir()
	destination, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = destination.Close() }()
	for _, directory := range []string{"internal/ui/dashboard/assets", "internal/ui/dashboard/modules", "internal/ui/resources", "internal/ui/resources/fonts", "web/demo"} {
		entries, err := os.ReadDir(filepath.Join("../..", directory))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			data, err := os.ReadFile(filepath.Join("../..", directory, entry.Name())) // #nosec G304 -- repository fixture inputs.
			if err != nil {
				t.Fatal(err)
			}
			name := filepath.Join(directory, entry.Name())
			if err := destination.MkdirAll(filepath.Dir(name), 0700); err != nil {
				t.Fatal(err)
			}
			if err := destination.WriteFile(name, data, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := generate(root, false); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(root, "docs/demo/_beacon/app.js")
	if err := os.WriteFile(name, []byte("stale"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := generate(root, true); err == nil {
		t.Fatal("check accepted stale embedded assets")
	}
	data, err := os.ReadFile(name) // #nosec G304 -- private fixture output.
	if err != nil || string(data) != "stale" {
		t.Fatal("check modified the generated output")
	}
	if err := generate(root, false); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs/demo/unlabelled.html"), []byte("unexpected"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := generate(root, true); err == nil {
		t.Fatal("check accepted an unexpected unlabelled demo page")
	}
}
