//go:build windows

package bundle

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestPublishedBundleVerificationWaitsForWindowsDeleteHandle(t *testing.T) {
	for _, scenario := range []string{"release", "cancel", "remain-locked"} {
		t.Run(scenario, func(t *testing.T) {
			directory := filepath.Join(t.TempDir(), "published")
			if err := createPrivateDir(directory); err != nil {
				t.Fatal(err)
			}
			content := []byte("verified published bytes")
			if err := os.WriteFile(filepath.Join(directory, "manifest.json"), content, 0600); err != nil {
				t.Fatal(err)
			}
			name, err := publicationPath(directory)
			if err != nil {
				t.Fatal(err)
			}
			// A concurrent move briefly opens the destination with DELETE access.
			// os.OpenRoot's share mode cannot coexist with that handle, even when
			// the move itself will fail because a complete destination exists.
			held, err := windows.CreateFile(name, windows.DELETE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = windows.CloseHandle(held) }()
			root, err := os.OpenRoot(directory)
			if root != nil {
				_ = root.Close()
			}
			if !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
				t.Fatalf("expected DELETE handle to deny OpenRoot, got %v", err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- verifyExisting(ctx, directory, map[string][]byte{"manifest.json": content}) }()
			select {
			case err := <-done:
				t.Fatalf("verification returned before the transient handle was released: %v", err)
			case <-time.After(25 * time.Millisecond):
			}
			if scenario == "cancel" {
				cancel()
			} else if scenario == "release" {
				if err := windows.CloseHandle(held); err != nil {
					t.Fatal(err)
				}
				held = windows.InvalidHandle
			}
			select {
			case err := <-done:
				switch scenario {
				case "cancel":
					if !errors.Is(err, context.Canceled) {
						t.Fatalf("verification ignored cancellation: %v", err)
					}
				case "remain-locked":
					if ctx.Err() != nil || !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
						t.Fatalf("verification did not fail within its lock budget: %v", err)
					}
				case "release":
					if err != nil {
						t.Fatal(err)
					}
				}
			case <-time.After(time.Second):
				t.Fatal("verification did not join after release/cancellation")
			}
		})
	}
}
