package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/platform/state"
)

func TestDoctorNativeBinaryReadOnlyBilingual(t *testing.T) {
	if os.Getenv("BEACON_DOCTOR_BINARY_TEST") != "1" {
		t.Skip("requires the explicitly built sibling command/test binary fixture")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	name := "beacon-doctor-fixture"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	binary := filepath.Join(filepath.Dir(self), name)
	directory := t.TempDir()
	configuration := config.Default()
	configuration.People.DisplayName = "রাফি %v {0}"
	configuration.People.Language = "bn"
	configPath, statePath := filepath.Join(directory, "config.toml"), filepath.Join(directory, "state.json")
	if err := config.Save(configPath, configuration); err != nil {
		t.Fatal(err)
	}
	if err := state.Save(statePath, state.State{}); err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(directory, "identity.key")
	if _, err := identity.Open(keyPath); err != nil {
		t.Fatal(err)
	}
	paths := []string{configPath, statePath, keyPath}
	before := make(map[string][]byte)
	for _, path := range paths {
		content, err := os.ReadFile(path) // #nosec G304 -- owned acceptance fixture.
		if err != nil {
			t.Fatal(err)
		}
		before[path] = content
	}
	for _, language := range []string{"en", "bn-Latn"} {
		ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
		// #nosec G204 -- fixed sibling acceptance binary and local diagnostic arguments; no environment-selected executable or shell.
		command := exec.CommandContext(ctx, binary, "--lang", language, "doctor", "--config", configPath, "--state", statePath, "--logs", filepath.Join(directory, "missing-logs"))
		output, err := command.CombinedOutput()
		cancel()
		if bytes.Contains(output, before[keyPath]) {
			t.Fatal("native doctor exposed private key bytes")
		}
		if err != nil {
			t.Fatalf("native %s doctor failed: %v\n%s", language, err, output)
		}
		text := string(output)
		if !strings.Contains(text, configuration.People.DisplayName) || !strings.Contains(text, keyPath) {
			t.Fatalf("native %s doctor lost profile/identity facts", language)
		}
		if language == "en" && (!strings.Contains(text, "Adding sites is optional.") || !strings.Contains(text, "Sites service:")) {
			t.Fatal("native English report lost optional-site/application checks")
		}
		if language == "bn-Latn" && (!strings.Contains(text, "[THIK] Porichoyer file:") || !strings.Contains(text, "Site jog kora apnar ichchha.") || !strings.Contains(text, "Pordar service:")) {
			t.Fatal("native Banglish report lost localized application checks")
		}
	}
	for _, path := range paths {
		after, err := os.ReadFile(path) // #nosec G304 -- owned acceptance fixture.
		if err != nil || !bytes.Equal(after, before[path]) {
			t.Fatal("native doctor modified configuration/state/key data")
		}
	}
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != len(paths) {
		t.Fatal("native doctor created additional files or directories")
	}
}
