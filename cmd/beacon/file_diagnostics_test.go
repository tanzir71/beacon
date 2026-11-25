package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/platform/config"
)

func TestFileDiagnosticsKeepNestedLanguageWithoutRepair(t *testing.T) {
	directory := t.TempDir()
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	configPath := filepath.Join(directory, "raw %v {0} বাংলা.toml")
	configuration := []byte("[sites.dashboard]\ntheme = \"ultraviolet\"\n")
	if err := root.WriteFile(filepath.Base(configPath), configuration, 0o600); err != nil {
		t.Fatal(err)
	}
	_, configErr := config.Load(configPath)
	if configErr == nil {
		t.Fatal("invalid theme unexpectedly accepted")
	}
	if got := i18n.ErrorText("bn", configErr); !strings.Contains(got, "Config jachai kora jayni") || !strings.Contains(got, "dashboard.theme auto, light, ba dark hote hobe") || !strings.Contains(got, "raw %v {0} বাংলা") {
		t.Fatalf("config error lost nested copy/data: %q", got)
	}
	if err := root.WriteFile("state.json", []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	var output, diagnostic bytes.Buffer
	if code := statusCommand([]string{"--state", filepath.Join(directory, "state.json")}, commandOutput{Writer: &output, language: "bn"}, commandOutput{Writer: &diagnostic, language: "bn"}); code != 1 || !strings.Contains(diagnostic.String(), "State bujhe pora jayni") {
		t.Fatalf("state CLI language/exit: %d %s", code, &diagnostic)
	}
	if _, err := identity.Open(filepath.Join(directory, "identity.key")); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile("identity.key", []byte("invalid private fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, keyErr := identity.Load(filepath.Join(directory, "identity.key"))
	if keyErr == nil || !strings.Contains(i18n.ErrorText("bn", keyErr), "Identity-te thik 64-ti hex okkhor thakte hobe") {
		t.Fatalf("identity error stayed English: %v", keyErr)
	}
	for name, want := range map[string][]byte{filepath.Base(configPath): configuration, "state.json": []byte("{"), "identity.key": []byte("invalid private fixture")} {
		got, err := root.ReadFile(name)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("diagnostic read repaired %s: %v", name, err)
		}
	}
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 3 {
		t.Fatalf("diagnostics created extra state: %v %v", entries, err)
	}
}
