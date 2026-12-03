package main

import (
	"encoding/json"
	"github.com/tanzir71/beacon/internal/invite"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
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
	remote := startPhoneApplication(t)
	api, err := newLocalAPI(app.State)
	if err != nil {
		t.Fatal(err)
	}
	defer api.client.CloseIdleConnections()
	remoteAPI, err := newLocalAPI(remote.State)
	if err != nil {
		t.Fatal(err)
	}
	defer remoteAPI.client.CloseIdleConnections()
	for _, pair := range [][2]*localAPI{{api, remoteAPI}, {remoteAPI, api}} {
		var invitation invite.Invitation
		deadline := time.Now().Add(10 * time.Second)
		for {
			err = pair[1].get(t.Context(), "/_beacon/api/contacts/invite", &invitation)
			if err == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal(err)
			}
			time.Sleep(10 * time.Millisecond)
		}
		if err := pair[0].post(t.Context(), "/_beacon/api/contacts/accept", map[string]string{"invite": invitation.Text, "petname": "Private remote name stays private"}); err != nil {
			t.Fatal(err)
		}
	}
	var remotePeople dashboard.PeopleSnapshot
	if err := remoteAPI.get(t.Context(), "/_beacon/api/people", &remotePeople); err != nil {
		t.Fatal(err)
	}
	wire, err := json.Marshal(struct {
		pathApplication
		Remote    pathApplication
		RemoteKey string
	}{app, remote, remotePeople.Identity.PublicKey})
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
