package bundle

import (
	"context"
	"crypto/rand"
	"os"
	"path/filepath"
)

// Workspace is a private, caller-owned working directory. The caller must keep
// it outside source site folders and stop its file users before Remove/Close.
// Close releases the directory handle; Remove explicitly deletes its contents.
type Workspace struct {
	Directory string
	parent    *os.Root
	name      string
}

// OpenPrivateRoot opens a caller-owned application-state directory with the same
// no-symlink/current-user-only policy as temporary transfer workspaces. The local
// caller must keep it outside every configured site source and close its users
// before closing this handle. No request path may select directory.
func OpenPrivateRoot(ctx context.Context, directory string) (*os.Root, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(directory)
	if err != nil {
		return nil, err
	}
	if err := noSymlinkParents(abs); err != nil {
		return nil, err
	}
	if err := ensurePrivateDir(abs); err != nil {
		return nil, err
	}
	return openPublishedRoot(ctx, abs)
}

// CreateWorkspace validates/creates a private parent with an existing trusted
// parent of its own, then creates an unpredictable owner-only child. Existing
// unsafe permissions and symlink parents are refused, never repaired in place.
func CreateWorkspace(ctx context.Context, parent string) (*Workspace, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(parent)
	if err != nil {
		return nil, err
	}
	if err := noSymlinkParents(abs); err != nil {
		return nil, err
	}
	if err := ensurePrivateDir(abs); err != nil {
		return nil, err
	}
	root, err := openPublishedRoot(ctx, abs)
	if err != nil {
		return nil, err
	}
	name := ".job-" + rand.Text()
	directory := filepath.Join(abs, name)
	if err := createPrivateDir(directory); err != nil {
		_ = root.Close()
		return nil, err
	}
	return &Workspace{Directory: directory, parent: root, name: name}, nil
}

// Remove is confined to this workspace's one child of the opened private root.
func (w *Workspace) Remove() error { return w.parent.RemoveAll(w.name) }

// OpenRoot resolves the child through its already opened private parent, so a
// replacement symlink cannot redirect reads outside the managed directory.
func (w *Workspace) OpenRoot() (*os.Root, error) { return w.parent.OpenRoot(w.name) }

// Close leaves files intact; callers explicitly choose whether to remove them.
func (w *Workspace) Close() error { return w.parent.Close() }
