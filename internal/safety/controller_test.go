package safety

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/tanzir71/beacon/internal/identity"
)

func TestQuiescedWipeSmoke(t *testing.T) {
	directory := t.TempDir()
	keyPath := filepath.Join(directory, "identity.key")
	id, err := identity.Open(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(directory, "state.json")
	controller := New(directory, state, id)
	if err := controller.Bind(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"state.json", "state.json.bak", "contacts.db", "contacts.db-wal", "messages.db", "messages.db-shm", ".identity-A1234", "keep.txt"} {
		if err := os.WriteFile(filepath.Join(directory, name), []byte("owned fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(directory, "ca"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"root-key.pem", "leaf-key.pem", "certificate-12345.tmp"} {
		if err := os.WriteFile(filepath.Join(directory, "ca", name), []byte("inert managed TLS fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(directory, ".beacon-offline", "cache"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, ".beacon-offline", "cache", "data"), []byte("cached fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(directory, ".beacon-internet", ".verify-fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, ".beacon-internet", ".verify-fixture", "0.der"), []byte("public certificate fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := controller.Request(t.Context(), "wipe"); !errors.Is(err, ErrConfirmation) {
		t.Fatal("untyped wipe admitted")
	}
	if _, err := identity.Load(keyPath); err != nil {
		t.Fatal("rejected request changed identity", err)
	}
	if _, err := controller.Request(t.Context(), Confirmation); err != nil {
		t.Fatal(err)
	}
	if err := controller.Perform(t.Context(), func(context.Context) error {
		if _, err := identity.Load(keyPath); err != nil {
			t.Fatal("deletion preceded quiescence")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"identity.key", ".identity-A1234", "state.json", "state.json.bak", "contacts.db", "contacts.db-wal", "messages.db", "messages.db-shm", "ca/root-key.pem", "ca/leaf-key.pem", "ca/certificate-12345.tmp", ".beacon-offline", ".beacon-internet"} {
		if _, err := os.Lstat(filepath.Join(directory, name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("managed data remained", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(directory, "keep.txt")); err != nil {
		t.Fatal("unrelated file was removed", err)
	}
	if controller.Snapshot("en").State != "completed" {
		t.Fatal("successful wipe was not completed")
	}
	second := t.TempDir()
	other, err := identity.Open(filepath.Join(second, "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	failed := New(second, filepath.Join(second, "state.json"), other)
	if err := failed.Bind(); err != nil {
		t.Fatal(err)
	}
	if _, err := failed.Request(t.Context(), Confirmation); err != nil {
		t.Fatal(err)
	}
	if err := failed.Perform(t.Context(), func(context.Context) error { return errors.New("owner still active") }); err == nil {
		t.Fatal("failed quiescence permitted deletion")
	}
	if _, err := identity.Load(filepath.Join(second, "identity.key")); err != nil {
		t.Fatal("failed quiescence removed a key", err)
	}
}
