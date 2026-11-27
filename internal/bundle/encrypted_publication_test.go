package bundle

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestEncryptedFilePublicationIsExclusiveAndContextOwned(t *testing.T) {
	for _, state := range []string{"absent", "file", "directory", "cancelled", "same path"} {
		t.Run(state, func(t *testing.T) {
			root, err := os.OpenRoot(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = root.Close() }()
			if err := root.WriteFile("source", []byte("complete ciphertext"), 0600); err != nil {
				t.Fatal(err)
			}
			source := filepath.Join(root.Name(), "source")
			destination := filepath.Join(root.Name(), "destination")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			switch state {
			case "file":
				if err := root.WriteFile("destination", []byte("existing winner"), 0600); err != nil {
					t.Fatal(err)
				}
			case "directory":
				if err := root.Mkdir("destination", 0700); err != nil {
					t.Fatal(err)
				}
			case "cancelled":
				cancel()
			case "same path":
				destination = source
			}
			err = publishEncryptedFile(ctx, source, destination)
			if state == "absent" {
				if data, readErr := root.ReadFile("destination"); err != nil || readErr != nil || string(data) != "complete ciphertext" {
					t.Fatal("exclusive publication did not expose complete bytes", err, readErr)
				}
				return
			}
			if err == nil || state == "cancelled" && !errors.Is(err, context.Canceled) {
				t.Fatal("publication accepted an existing or cancelled destination", state, err)
			}
			if data, err := root.ReadFile("source"); err != nil || string(data) != "complete ciphertext" {
				t.Fatal("failed publication changed its source", err)
			}
			if state == "file" {
				if data, err := root.ReadFile("destination"); err != nil || string(data) != "existing winner" {
					t.Fatal("publication replaced the competing file", err)
				}
			}
			if state == "directory" {
				if stat, err := root.Stat("destination"); err != nil || !stat.IsDir() {
					t.Fatal("publication replaced the existing directory", err)
				}
			}
		})
	}
}

func TestEncryptedPlatformPublicationCannotReplaceARacingWinner(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	type outcome struct {
		content string
		err     error
	}
	results := make(chan outcome, 8)
	start := make(chan struct{})
	type candidate struct{ name, content string }
	candidates := make([]candidate, cap(results))
	for index := range cap(results) {
		name, content := fmt.Sprintf("source-%d", index), fmt.Sprintf("complete ciphertext %d", index)
		if err := root.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		candidates[index] = candidate{name, content}
	}
	for _, candidate := range candidates {
		go func() {
			<-start
			// Call the platform primitive directly: a preflight Lstat cannot
			// substitute for atomic exclusion of an existing/racing winner.
			results <- outcome{candidate.content, moveEncryptedFile(t.Context(), filepath.Join(root.Name(), candidate.name), filepath.Join(root.Name(), "destination"))}
		}()
	}
	close(start)
	winner := ""
	successes := 0
	for range cap(results) {
		result := <-results
		if result.err == nil {
			winner = result.content
			successes++
		}
	}
	if data, err := root.ReadFile("destination"); successes != 1 || err != nil || string(data) != winner {
		t.Fatal("platform publication replaced a winner or exposed partial bytes", successes, err)
	}
}
