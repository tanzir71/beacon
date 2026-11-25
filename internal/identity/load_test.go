package identity

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestReadOnlyLoadNeverInitializesOrRepairsIdentity(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	missing := filepath.Join(directory, "not-created", "identity.key")
	if _, err := Load(missing); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing identity load: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(missing)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("read-only load created a state directory: %v", err)
	}
	path := filepath.Join(directory, "identity.key")
	original, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path) // #nosec G304 -- owned test identity.
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil || loaded.NostrPublicKey() != original.NostrPublicKey() {
		t.Fatalf("read-only load changed the identity: %v", err)
	}
	after, err := os.ReadFile(path) // #nosec G304 -- owned test identity.
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("read-only load rewrote the identity")
	}
	if err := os.WriteFile(path, []byte("invalid key data"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("read-only load accepted an invalid key")
	}
	after, err = os.ReadFile(path) // #nosec G304 -- owned invalid fixture.
	if err != nil || string(after) != "invalid key data" {
		t.Fatal("read-only load repaired or replaced invalid data")
	}
}
