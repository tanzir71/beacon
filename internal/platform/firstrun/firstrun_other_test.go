//go:build !windows

package firstrun

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/tanzir71/beacon/internal/identity"
)

func TestSetupRejectsInsecureExistingKey(t *testing.T) {
	options := testOptions(t)
	keyPath := filepath.Join(filepath.Dir(options.StatePath), "identity.key")
	if _, err := identity.Open(keyPath); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(keyPath) // #nosec G304 -- Fixed identity filename under testOptions' private t.TempDir state directory.
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(keyPath, 0o644); err != nil { // #nosec G302 -- Deliberately insecure test fixture verifies setup rejects world-readable keys without repairing them.
		t.Fatal(err)
	}
	if _, err := complete(context.Background(), options, "Name", "", false); err == nil {
		t.Fatal("setup accepted world-readable key")
	}
	assertAbsent(t, options.StatePath)
	assertAbsent(t, options.ConfigPath)
	after, err := os.ReadFile(keyPath) // #nosec G304 -- Re-read the same private fixture to prove setup did not replace the insecure key.
	if err != nil || string(before) != string(after) {
		t.Fatalf("insecure key changed: %v", err)
	}
	info, err := os.Stat(keyPath)
	if err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("setup repaired insecure key: %v", err)
	}
}
