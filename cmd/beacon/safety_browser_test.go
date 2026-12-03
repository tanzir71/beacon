package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/platform/config"
)

func TestSafetyBrowserApplicationFixture(t *testing.T) {
	directory := os.Getenv("BEACON_SAFETY_BROWSER_DIRECTORY")
	if directory == "" {
		t.Skip("requires owned browser coordination")
	}
	control, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = control.Close() }()
	source := t.TempDir()
	content := []byte("<p>Keep this site</p>")
	if err := os.WriteFile(filepath.Join(source, "index.html"), content, 0600); err != nil {
		t.Fatal(err)
	}
	app := startPathApplicationConfigured(t, t.TempDir(), func(c *config.Config) { c.Server.RegisteredApps = []string{source} })
	stateDirectory := filepath.Dir(app.State)
	if err := os.WriteFile(filepath.Join(stateDirectory, "keep.txt"), []byte("unrelated file"), 0600); err != nil {
		t.Fatal(err)
	}
	wire, err := json.Marshal(app)
	if err != nil {
		t.Fatal(err)
	}
	if err := control.WriteFile("session.json", wire, 0600); err != nil {
		t.Fatal(err)
	}
	deadline := time.NewTimer(90 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-app.Finished:
			app.Stop()
			for _, name := range []string{"identity.key", "messages.db", "contacts.db", "state.json"} {
				if _, err := os.Lstat(filepath.Join(stateDirectory, name)); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("browser wipe left managed data", name, err)
				}
			}
			for _, name := range []string{"keep.txt", "config.toml"} {
				if _, err := os.Stat(filepath.Join(stateDirectory, name)); err != nil {
					t.Fatal("wipe changed unrelated/config file", name, err)
				}
			}
			data, err := os.ReadFile(filepath.Join(source, "index.html"))
			if err != nil || !bytes.Equal(data, content) {
				t.Fatal("wipe changed site source", err)
			}
			if err := control.WriteFile("completed", []byte("completed"), 0600); err != nil {
				t.Fatal(err)
			}
			return
		case <-ticker.C:
			if _, err := control.Stat("stop"); err == nil {
				return
			}
		case <-deadline.C:
			t.Fatal("browser did not complete Safety flow")
		}
	}
}
