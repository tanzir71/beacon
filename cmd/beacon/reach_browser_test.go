package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/identity"
)

// Both nodes run the actual serve command. Discovery and Beacon answers are
// real; the control file never substitutes API, transport or reach data.
func TestReachBrowserApplicationFixture(t *testing.T) {
	directory := os.Getenv("BEACON_REACH_BROWSER_DIRECTORY")
	if directory == "" {
		t.Skip("requires an owned browser coordination directory")
	}
	control, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = control.Close() }()
	a, b := startPathApplication(t), startPathApplication(t)
	other, err := identity.Load(filepath.Join(filepath.Dir(b.State), "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string]string{"url": a.URL, "token": a.Token, "state": a.State, "otherState": b.State, "otherKey": other.NostrPublicKey().Hex()})
	if err != nil {
		t.Fatal(err)
	}
	if err := control.WriteFile("session.tmp", data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := control.Rename("session.tmp", "session.json"); err != nil {
		t.Fatal(err)
	}
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.NewTimer(100 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case <-deadline.C:
			t.Fatal("reach browser did not request shutdown")
		case <-ticker.C:
			if _, err := control.Stat("stop"); err == nil {
				return
			}
		}
	}
}
