//go:build !windows

package identity

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOwnerOnlyPermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "identity.key")
	if _, err := Open(path); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatal("key is not owner-only", err)
	}
	if err := os.Chmod(path, 0o644); err != nil { // #nosec G302 -- deliberately unsafe test key; Open must reject it.
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil {
		t.Fatal("accepted broadly readable key")
	}
}

func TestRejectSymlinkIdentity(t *testing.T) {
	dir := t.TempDir()
	path, link := filepath.Join(dir, "identity.key"), filepath.Join(dir, "link.key")
	if _, err := Open(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(link); err == nil {
		t.Fatal("accepted symlink identity")
	}
}
