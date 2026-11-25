//go:build windows

package bundle

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestBundlePublicationWaitsForWindowsDirectoryHandle(t *testing.T) {
	for _, scenario := range []string{"release", "cancel", "remain-locked"} {
		t.Run(scenario, func(t *testing.T) {
			parent := t.TempDir()
			source, destination := filepath.Join(parent, "staging"), filepath.Join(parent, "published")
			if err := os.Mkdir(source, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(source, "manifest.json"), []byte("complete staged bytes"), 0600); err != nil {
				t.Fatal(err)
			}
			// OpenRoot pins the directory without Windows delete sharing, as a
			// concurrent filesystem reader can while inspecting staged content.
			held, err := os.OpenRoot(source)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = held.Close() }()
			if err := os.Rename(source, destination); !errors.Is(err, windows.ERROR_SHARING_VIOLATION) && !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
				t.Fatalf("expected the held handle to deny rename, got %v", err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- publishDirectory(ctx, source, destination) }()
			select {
			case err := <-done:
				t.Fatalf("publication returned before the transient handle was released: %v", err)
			case <-time.After(25 * time.Millisecond):
			}
			if scenario == "cancel" {
				cancel()
			} else if scenario == "release" {
				if err := held.Close(); err != nil {
					t.Fatal(err)
				}
			}
			select {
			case err := <-done:
				if scenario == "remain-locked" {
					if ctx.Err() != nil || (!errors.Is(err, windows.ERROR_SHARING_VIOLATION) && !errors.Is(err, windows.ERROR_ACCESS_DENIED)) {
						t.Fatalf("permanent lock did not fail within the publication budget: %v", err)
					}
				} else if scenario == "cancel" {
					if !errors.Is(err, context.Canceled) {
						t.Fatalf("publication ignored cancellation: %v", err)
					}
					if _, err := os.Stat(destination); !errors.Is(err, os.ErrNotExist) {
						t.Fatalf("canceled publication created a destination: %v", err)
					}
				} else {
					if err != nil {
						t.Fatal(err)
					}
					data, err := os.ReadFile(filepath.Join(destination, "manifest.json")) // #nosec G304 -- test-owned publication path.
					if err != nil || string(data) != "complete staged bytes" {
						t.Fatalf("publication changed staged content: %q %v", data, err)
					}
				}
			case <-time.After(time.Second):
				t.Fatal("publication did not join after release/cancellation")
			}
		})
	}
}

func TestWindowsPublicationPreservesDestinationsAndLongPaths(t *testing.T) {
	parent := t.TempDir()
	for range 5 {
		parent = filepath.Join(parent, strings.Repeat("segment", 7))
	}
	if err := os.MkdirAll(parent, 0700); err != nil {
		t.Fatal(err)
	}
	source, destination := filepath.Join(parent, "staging"), filepath.Join(parent, "published")
	if err := os.Mkdir(source, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(destination, 0700); err != nil {
		t.Fatal(err)
	}
	if err := publishDirectory(context.Background(), source, destination); err == nil {
		t.Fatal("publication replaced a preexisting empty directory")
	}
	if err := os.Remove(destination); err != nil {
		t.Fatal(err)
	}
	if err := publishDirectory(context.Background(), source, destination); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(destination); err != nil {
		t.Fatalf("long publication path is missing: %v", err)
	}
}
