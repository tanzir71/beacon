package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/invite"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

func TestContactInvitesUseActualCLIStoreAndOperatorBoundary(t *testing.T) {
	a, b := startPathApplication(t), startPathApplication(t)
	apiA, err := newLocalAPI(a.State)
	if err != nil {
		t.Fatal(err)
	}
	defer apiA.client.CloseIdleConnections()
	apiB, err := newLocalAPI(b.State)
	if err != nil {
		t.Fatal(err)
	}
	defer apiB.client.CloseIdleConnections()
	var invitation invite.Invitation
	deadline := time.Now().Add(5 * time.Second)
	for {
		err = apiB.get(t.Context(), "/_beacon/api/contacts/invite", &invitation)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("invite owner not ready", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	for _, path := range []string{"/_beacon/api/contacts", "/_beacon/api/contacts/invite", "/_beacon/api/contacts/accept", "/_beacon/api/contacts/verify"} {
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, a.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if response.StatusCode != http.StatusForbidden {
			t.Fatalf("unpaired %s: %d", path, response.StatusCode)
		}
	}
	command := func(state string, args ...string) (int, []byte) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := areaCommand("people", append(args, "--state", state), &stdout, &stderr)
		if code != 0 {
			return code, stderr.Bytes()
		}
		return code, stdout.Bytes()
	}
	if code, body := command(a.State, "accept", "--invite", invitation.Text, "--name", "Private friend <literal>"); code != 0 {
		t.Fatal("accept", string(body))
	}
	read := func() dashboard.Contact {
		t.Helper()
		code, body := command(a.State, "list")
		if code != 0 {
			t.Fatal("list", string(body))
		}
		var snapshot struct {
			Contacts []dashboard.Contact `json:"contacts"`
		}
		if err := json.Unmarshal(body, &snapshot); err != nil || len(snapshot.Contacts) != 1 {
			t.Fatal("contact list", string(body), err)
		}
		return snapshot.Contacts[0]
	}
	contact := read()
	if contact.Verified || contact.Name != "Private friend <literal>" {
		t.Fatal("invite auto-verified", contact)
	}
	if code, _ := command(a.State, "verify", "--peer", contact.PublicKey, "--safety-number", "wrong"); code == 0 {
		t.Fatal("wrong number accepted")
	}
	if read().Verified {
		t.Fatal("wrong comparison changed persisted trust")
	}
	if code, body := command(a.State, "verify", "--peer", contact.PublicKey, "--safety-number", contact.SafetyNumber); code != 0 {
		t.Fatal("verify", string(body))
	}
	if !read().Verified {
		t.Fatal("explicit comparison not persisted")
	}
	// The public discovery response cannot reveal local contact names or trust.
	var public json.RawMessage
	if err := apiA.get(t.Context(), "/_beacon/api/people", &public); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(public, []byte("Private friend")) || bytes.Contains(public, []byte("safety_number")) {
		t.Fatal("contact data leaked into discovery")
	}
	apiA.token = ""
	if err := apiA.post(t.Context(), "/_beacon/api/network/paths", map[string]string{"mode": "internet"}); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for {
		var paths dashboard.DeliveryPaths
		if err := apiA.get(t.Context(), "/_beacon/api/network/paths", &paths); err != nil {
			t.Fatal(err)
		}
		if paths.Policy.Mode == "internet" && !paths.LAN.Running {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("transport did not stop")
		}
		time.Sleep(10 * time.Millisecond)
	}
	deadline = time.Now().Add(5 * time.Second)
	for {
		var saved struct {
			Contacts []dashboard.Contact `json:"contacts"`
		}
		err := apiA.get(t.Context(), "/_beacon/api/contacts", &saved)
		if err == nil && len(saved.Contacts) == 1 && saved.Contacts[0].Verified && !saved.Contacts[0].Reachable {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("offline store/trust unavailable", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
