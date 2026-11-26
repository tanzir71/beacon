package main

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestContactsBrowserApplicationFixture(t *testing.T) {
	directory := os.Getenv("BEACON_CONTACTS_BROWSER_DIRECTORY")
	if directory == "" {
		t.Skip("requires an owned browser coordination directory")
	}
	control, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = control.Close() }()
	a, b := startPathApplication(t), startPathApplication(t)
	data, err := json.Marshal(map[string]pathApplication{"a": a, "b": b})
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
	deadline := time.NewTimer(120 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case <-deadline.C:
			t.Fatal("contact browser did not request shutdown")
		case <-ticker.C:
			if _, err := control.Stat("stop"); err == nil {
				return
			}
		}
	}
}
