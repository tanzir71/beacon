package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/invite"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

func spokenCLI(t *testing.T, app pathApplication, area string, args ...string) []byte {
	t.Helper()
	var out, diagnostic bytes.Buffer
	if code := areaCommand(area, append(args, "--state", app.State), &out, &diagnostic); code != 0 {
		t.Fatal("spoken CLI", code, diagnostic.String())
	}
	return out.Bytes()
}

func spokenApplications(t *testing.T) (a, b, r pathApplication, public string) {
	t.Helper()
	r, a, b = startPathApplication(t), startPathApplication(t), startPathApplication(t)
	api, err := newLocalAPI(r.State)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(api.client.CloseIdleConnections)
	spokenCLI(t, r, "network", "lighthouse", "start", "--role", "rendezvous", "--confirm", "rendezvous")
	deadline := time.Now().Add(5 * time.Second)
	for {
		var status lighthouse.Snapshot
		if err := api.get(t.Context(), "/_beacon/api/network/lighthouse", &status); err != nil {
			t.Fatal(err)
		}
		if slices.Contains(status.ActiveRoles, lighthouse.Rendezvous) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("lighthouse did not become active")
		}
		time.Sleep(10 * time.Millisecond)
	}
	var introduction invite.Invitation
	if err := api.get(t.Context(), "/_beacon/api/contacts/invite", &introduction); err != nil {
		t.Fatal(err)
	}
	wire, err := invite.Decode(introduction.Text, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	record, err := addressbook.Verify(wire, time.Now())
	if err != nil || !slices.Contains(record.Roles, lighthouse.Rendezvous) {
		t.Fatal("actual role introduction", err)
	}
	public = record.PublicKey
	for _, app := range []pathApplication{a, b} {
		client, err := newLocalAPI(app.State)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(client.client.CloseIdleConnections)
		if err := client.post(t.Context(), "/_beacon/api/contacts/accept", map[string]string{"invite": introduction.Text, "petname": "Spoken lighthouse"}); err != nil {
			t.Fatal(err)
		}
		deadline = time.Now().Add(5 * time.Second)
		for {
			var targets struct {
				Lighthouses []string `json:"lighthouses"`
			}
			err := client.get(t.Context(), "/_beacon/api/contacts/spoken", &targets)
			if err == nil && slices.Contains(targets.Lighthouses, public) {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("introduced lighthouse not connected", err)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	return
}

func TestSpokenApplicationSmoke(t *testing.T) {
	a, b, _, public := spokenApplications(t)
	for _, path := range []string{"/_beacon/api/contacts/spoken", "/_beacon/api/contacts/spoken/offer", "/_beacon/api/contacts/spoken/join", "/_beacon/api/contacts/spoken/cancel"} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, a.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if response.StatusCode != http.StatusForbidden {
			t.Fatal("guest read private invitation state", path, response.StatusCode)
		}
	}
	var offer invite.Invitation
	if err := json.Unmarshal(spokenCLI(t, a, "people", "spoken", "offer", "--lighthouse", public), &offer); err != nil {
		t.Fatal(err)
	}
	spokenCLI(t, b, "people", "spoken", "join", "--lighthouse", public, "--words", offer.Text, "--name", "Spoken smoke friend")
	api, err := newLocalAPI(b.State)
	if err != nil {
		t.Fatal(err)
	}
	defer api.client.CloseIdleConnections()
	var result struct {
		Contacts []dashboard.Contact `json:"contacts"`
	}
	if err := api.get(t.Context(), "/_beacon/api/contacts", &result); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, contact := range result.Contacts {
		if contact.Name == "Spoken smoke friend" {
			found = true
			if contact.Verified || contact.VerifiedAt != 0 || contact.SafetyNumber == "" {
				t.Fatal("spoken contact bypassed human comparison")
			}
		}
	}
	if !found {
		t.Fatal("actual PAKE did not save contact")
	}
	spokenCLI(t, a, "people", "spoken", "cancel")
}

func TestSpokenBrowserApplicationFixture(t *testing.T) {
	directory := os.Getenv("BEACON_SPOKEN_BROWSER_DIRECTORY")
	if directory == "" {
		t.Skip("requires an owned browser coordination directory")
	}
	control, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = control.Close() }()
	a, b, _, public := spokenApplications(t)
	data, err := json.Marshal(map[string]any{"a": a, "b": b, "lighthouse": public})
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
			t.Fatal("spoken browser did not request shutdown")
		case <-ticker.C:
			if _, err := control.Stat("stop"); err == nil {
				return
			}
		}
	}
}
