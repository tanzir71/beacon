package main

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestPhoneBrowserApplicationFixture(t *testing.T) {
	directory := os.Getenv("BEACON_PHONE_BROWSER_DIRECTORY")
	if directory == "" {
		t.Skip("requires an owned browser coordination directory")
	}
	control, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = control.Close() }()
	app := startPhoneApplication(t)
	wire, err := json.Marshal(app)
	if err != nil {
		t.Fatal(err)
	}
	if err := control.WriteFile("session.tmp", wire, 0600); err != nil {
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
			t.Fatal("phone browser did not request shutdown")
		case <-ticker.C:
			if _, err := control.Stat("stop"); err == nil {
				return
			}
		}
	}
}
