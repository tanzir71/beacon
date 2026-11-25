//go:build !windows

package bundle

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestUnixCachePermissions(t *testing.T) {
	p, _, _ := exported(t)
	root := filepath.Join(t.TempDir(), "cache")
	r, err := Import(context.Background(), p, root)
	if err != nil {
		t.Fatal(err)
	}
	if err := filepath.WalkDir(root, func(name string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		want := os.FileMode(0600)
		if d.IsDir() {
			want = 0700
		}
		if info.Mode().Perm() != want {
			t.Errorf("%s mode=%o want=%o", name, info.Mode().Perm(), want)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0755); err != nil { // #nosec G302 -- deliberately unsafe test cache; Import must reject it.
		t.Fatal(err)
	}
	if _, err := Import(context.Background(), p, root); err == nil {
		t.Fatal("accepted public cache root")
	}
	if _, err := os.Stat(r.Directory); err != nil {
		t.Fatal("modified existing bundle", err)
	}
}
