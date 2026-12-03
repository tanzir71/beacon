package identity

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestIdentityRecoveryCodeSmoke(t *testing.T) {
	first, err := Open(filepath.Join(t.TempDir(), "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	code, err := first.RecoveryCode()
	if err != nil || len(code) != 63 {
		t.Fatal("SDK recovery code unavailable", err)
	}
	path := filepath.Join(t.TempDir(), "restored.key")
	restored, err := RestoreCode(path, code)
	if err != nil {
		t.Fatal(err)
	}
	if restored.PeerID() != first.PeerID() || restored.NostrPublicKey() != first.NostrPublicKey() {
		t.Fatal("recovery changed either identity")
	}
	if _, err := RestoreCode(path, code); err != nil {
		t.Fatal("equal recovery was not idempotent", err)
	}
	other, err := Open(filepath.Join(t.TempDir(), "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	otherCode, err := other.RecoveryCode()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreCode(path, otherCode); !errors.Is(err, ErrRecoveryExists) {
		t.Fatal("recovery replaced an existing identity", err)
	}
	badPath := filepath.Join(t.TempDir(), "not-created.key")
	damaged := code[:len(code)-1] + "!"
	if _, err := RestoreCode(badPath, damaged); !errors.Is(err, ErrRecoveryCode) {
		t.Fatal("malformed code accepted")
	}
	if _, err := os.Lstat(badPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("bad recovery created state")
	}
	if _, err := Load(path); err != nil {
		t.Fatal("restored key failed normal permission/load checks", err)
	}
}
