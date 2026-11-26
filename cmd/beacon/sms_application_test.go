package main

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/tanzir71/beacon/internal/invite"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

func TestSMSCodeTransfersAnAuthenticatedContactWithTransportOff(t *testing.T) {
	a, b := startPathApplication(t), startPathApplication(t)
	cli := func(app pathApplication, area string, args ...string) (int, []byte) {
		t.Helper()
		var out, diagnostic bytes.Buffer
		code := areaCommand(area, append(args, "--state", app.State), &out, &diagnostic)
		if code != 0 {
			return code, diagnostic.Bytes()
		}
		return code, out.Bytes()
	}
	var invitation invite.Invitation
	deadline := time.Now().Add(5 * time.Second)
	for {
		code, body := cli(b, "people", "invite", "--format", "sms")
		if code == 0 {
			if err := json.Unmarshal(body, &invitation); err != nil {
				t.Fatal(err)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("SMS owner not ready", string(body))
		}
		time.Sleep(10 * time.Millisecond)
	}
	if invitation.Format != "sms" || utf8.RuneCountInString(invitation.Text) > 160 || invitation.Characters != utf8.RuneCountInString(invitation.Text) || len(invitation.PNG) != 0 {
		t.Fatal("SMS response shape", invitation.Characters)
	}
	api, err := newLocalAPI(a.State)
	if err != nil {
		t.Fatal(err)
	}
	defer api.client.CloseIdleConnections()
	if code, body := cli(a, "network", "paths", "--mode", "internet"); code != 0 {
		t.Fatal("stop transport", string(body))
	}
	deadline = time.Now().Add(5 * time.Second)
	for {
		var paths dashboard.DeliveryPaths
		if err := api.get(t.Context(), "/_beacon/api/network/paths", &paths); err != nil {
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
		var ready struct {
			Contacts []dashboard.Contact `json:"contacts"`
		}
		if err := api.get(t.Context(), "/_beacon/api/contacts", &ready); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("offline contact store unavailable")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if code, body := cli(a, "people", "accept", "--invite", invitation.Text, "--name", "SMS friend <literal>"); code != 0 {
		t.Fatal("accept", string(body))
	}
	var saved struct {
		Contacts []dashboard.Contact `json:"contacts"`
	}
	if err := api.get(t.Context(), "/_beacon/api/contacts", &saved); err != nil || len(saved.Contacts) != 1 || saved.Contacts[0].Verified || saved.Contacts[0].Reachable {
		t.Fatal("incorrect SMS acceptance evidence", saved, err)
	}
	if code, body := cli(a, "people", "verify", "--peer", saved.Contacts[0].PublicKey, "--safety-number", saved.Contacts[0].SafetyNumber); code != 0 {
		t.Fatal("verify", string(body))
	}
	if err := api.get(t.Context(), "/_beacon/api/contacts", &saved); err != nil || !saved.Contacts[0].Verified {
		t.Fatal("comparison not saved", err)
	}
	if code, _ := cli(a, "people", "invite", "--format", "unknown"); code != 2 {
		t.Fatal("invalid format accepted", code)
	}
}
