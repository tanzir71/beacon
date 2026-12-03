package main

import (
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/identity"
)

func TestSquaresBrowserApplicationFixture(t *testing.T) {
	directory := os.Getenv("BEACON_SQUARES_BROWSER_DIRECTORY")
	if directory == "" {
		t.Skip("requires owned browser coordination")
	}
	control, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = control.Close() }()
	source, viewer := startPathApplication(t), startPathApplication(t)
	sourceID, err := identity.Load(filepath.Join(filepath.Dir(source.State), "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	viewerID, err := identity.Load(filepath.Join(filepath.Dir(viewer.State), "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	scope := "network:browser-" + strings.ToLower(rand.Text())
	wire, err := json.Marshal(map[string]any{"source": source, "viewer": viewer, "source_key": sourceID.NostrPublicKey().Hex(), "viewer_key": viewerID.NostrPublicKey().Hex(), "scope": scope})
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
		case <-deadline.C:
			t.Fatal("Squares browser did not finish")
		case <-ticker.C:
			if _, err := control.Stat("stop"); err == nil {
				if _, err := control.Stat("passed"); err == nil {
					for index, app := range []pathApplication{source, viewer} {
						api, err := newLocalAPI(app.State)
						if err != nil {
							t.Fatal(err)
						}
						var view events.SquareSnapshot
						err = api.get(t.Context(), "/_beacon/api/squares", &view)
						api.client.CloseIdleConnections()
						if err != nil || len(view.Scopes) != 0 || index == 1 && (len(view.Muted) != 1 || view.Muted[0] != sourceID.NostrPublicKey().Hex()) {
							t.Fatal("browser did not persist mute or withdraw scopes", view, err)
						}
					}
				}
				return
			}
		}
	}
}
