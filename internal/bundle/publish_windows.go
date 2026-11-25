//go:build windows

package bundle

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

// Windows readers may briefly hold a staging directory without delete sharing.
// Retry only that platform's access/sharing failures, for at most half a second,
// while the destination is absent. An existing winner always goes back to the
// caller for full verification; permissions and overwrite rules are unchanged.
func publishDirectory(ctx context.Context, source, destination string) error {
	from, err := publicationPath(source)
	if err != nil {
		return err
	}
	to, err := publicationPath(destination)
	if err != nil {
		return err
	}
	deadline := time.Now().Add(500 * time.Millisecond)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		// os.Rename requests MOVEFILE_REPLACE_EXISTING. Concurrent replacement
		// attempts can briefly lock the winner against verification on Windows.
		// Publication never needs replacement, including an empty destination.
		err := windows.MoveFileEx(from, to, 0)
		if err == nil || (!errors.Is(err, windows.ERROR_ACCESS_DENIED) && !errors.Is(err, windows.ERROR_SHARING_VIOLATION)) {
			return publicationError(source, destination, err)
		}
		if _, statErr := os.Lstat(destination); !errors.Is(statErr, os.ErrNotExist) {
			return publicationError(source, destination, err)
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return publicationError(source, destination, err)
		}
		timer := time.NewTimer(min(20*time.Millisecond, remaining))
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func publicationPath(name string) (*uint16, error) {
	absolute, err := filepath.Abs(name)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(absolute, `\\?\`) {
		if strings.HasPrefix(absolute, `\\`) {
			absolute = `\\?\UNC\` + absolute[2:]
		} else {
			absolute = `\\?\` + absolute
		}
	}
	return windows.UTF16PtrFromString(absolute)
}

func publicationError(source, destination string, err error) error {
	if err == nil {
		return nil
	}
	return &os.LinkError{Op: "publish", Old: source, New: destination, Err: err}
}

// Failed concurrent moves may briefly retain DELETE handles on the winner.
// OpenRoot does not share DELETE access. Retry only ERROR_SHARING_VIOLATION;
// ACL failures, changed bytes and unsafe paths still fail without retry.
func openPublishedRoot(ctx context.Context, directory string) (*os.Root, error) {
	deadline := time.Now().Add(500 * time.Millisecond)
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		root, err := os.OpenRoot(directory)
		if !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
			return root, err
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return nil, err
		}
		timer := time.NewTimer(min(20*time.Millisecond, remaining))
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}
