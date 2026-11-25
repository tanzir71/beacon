//go:build windows

package bundle

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsInheritedCachePermissionsRejected(t *testing.T) {
	p, _, _ := exported(t)
	root := filepath.Join(t.TempDir(), "inherited-cache")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := Import(context.Background(), p, root); err == nil {
		t.Fatal("accepted unprotected inherited DACL")
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatal("unsafe root changed", entries, err)
	}
}
