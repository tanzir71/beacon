package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/invite"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

// An opt-in live fixture, separate from the ordinary focused smoke command.
func TestPeerSiteBrowserApplicationFixture(t *testing.T) {
	directory := os.Getenv("BEACON_PEER_SITE_BROWSER_DIRECTORY")
	if directory == "" {
		t.Skip("requires an owned browser coordination directory")
	}
	control, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = control.Close() }()
	root := t.TempDir()
	folder := filepath.Join(root, "remote-demo")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "index.html"), []byte(`<!doctype html><html><head><meta charset="utf-8"><title>Remote origin demo</title></head><body><h1>Remote origin demo</h1><p>Served through the authenticated peer site gateway.</p><script>window.peerSiteLoaded=true</script></body></html>`), 0600); err != nil {
		t.Fatal(err)
	}
	app := startPathApplication(t)
	remote := startPathApplicationConfigured(t, t.TempDir(), func(c *config.Config) { c.Server.AppsRoots = []string{root} })
	remoteKey := acceptPeerSiteContacts(t, app, remote)
	publish := func() {
		wire, err := json.Marshal(struct {
			pathApplication
			Remote    pathApplication
			RemoteKey string
		}{app, remote, remoteKey})
		if err != nil {
			t.Fatal(err)
		}
		if err := control.WriteFile("session.tmp", wire, 0600); err != nil {
			t.Fatal(err)
		}
		if err := control.Rename("session.tmp", "session.json"); err != nil {
			t.Fatal(err)
		}
	}
	publish()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.NewTimer(180 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case <-deadline.C:
			t.Fatal("peer-site browser did not request shutdown")
		case <-ticker.C:
			if _, err := control.Stat("stop-host"); err == nil {
				remote.Stop()
				if err := control.Remove("stop-host"); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := control.Stat("restart-viewer"); err == nil {
				app.Stop()
				app = startPathApplicationIn(t, filepath.Dir(app.State))
				publish()
				if err := control.Remove("restart-viewer"); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := control.Stat("stop"); err == nil {
				return
			}
		}
	}
}

func acceptPeerSiteContacts(t *testing.T, app, remote pathApplication) string {
	t.Helper()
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
		if err := pair[0].post(t.Context(), "/_beacon/api/contacts/accept", map[string]string{"invite": invitation.Text, "petname": "Remote test contact"}); err != nil {
			t.Fatal(err)
		}
	}
	var people dashboard.PeopleSnapshot
	if err := remoteAPI.get(t.Context(), "/_beacon/api/people", &people); err != nil {
		t.Fatal(err)
	}
	return people.Identity.PublicKey
}
