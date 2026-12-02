package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/invite"
	"github.com/tanzir71/beacon/internal/links/addressbook"
)

type lighthouseCommandFacts struct {
	Available       bool     `json:"available"`
	Enabled         bool     `json:"enabled"`
	Active          bool     `json:"active"`
	Role            string   `json:"role"`
	Generation      uint64   `json:"generation"`
	ConnectionLimit int      `json:"connection_limit"`
	Roles           []string `json:"roles"`
	ActiveRoles     []string `json:"active_roles"`
}

func TestLighthouseCommandUsesActualSessionOwnerWithoutSavingExposure(t *testing.T) {
	app := startPathApplication(t)
	before, err := os.ReadFile(app.Config)
	if err != nil {
		t.Fatal(err)
	}
	call := func(arguments ...string) lighthouseCommandFacts {
		t.Helper()
		var out, diagnostic bytes.Buffer
		args := append(append([]string{"lighthouse"}, arguments...), "--state", app.State)
		if code := areaCommand("network", args, &out, &diagnostic); code != 0 {
			t.Fatal("lighthouse command failed", code, diagnostic.String())
		}
		var facts lighthouseCommandFacts
		if err := json.Unmarshal(out.Bytes(), &facts); err != nil || facts.Role != "rendezvous" {
			t.Fatal("CLI lost the actual role facts", out.String(), err)
		}
		return facts
	}
	wait := func(label string, check func(lighthouseCommandFacts) bool) lighthouseCommandFacts {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			facts := call("status")
			if check(facts) {
				return facts
			}
			if time.Now().After(deadline) {
				t.Fatal(label, facts)
			}
			time.Sleep(time.Millisecond)
		}
	}
	initial := wait("session owner unavailable", func(f lighthouseCommandFacts) bool { return f.Available })
	if initial.Enabled || initial.Active || initial.ConnectionLimit != 32 {
		t.Fatal("fresh app exposed rendezvous", initial)
	}
	started := call("start", "--role", "rendezvous", "--confirm", "rendezvous")
	if !started.Enabled || started.Generation <= initial.Generation {
		t.Fatal("explicit action did not reach its owner", started)
	}
	wait("accepted role never became a real live service", func(f lighthouseCommandFacts) bool {
		return f.Active && f.Generation == started.Generation && f.ConnectionLimit == 512
	})
	var inviteOut, inviteError bytes.Buffer
	if code := areaCommand("people", []string{"invite", "--format", "qr", "--state", app.State}, &inviteOut, &inviteError); code != 0 {
		t.Fatal("share rendezvous invitation", code, inviteError.String())
	}
	var invitation invite.Invitation
	if err := json.Unmarshal(inviteOut.Bytes(), &invitation); err != nil {
		t.Fatal(err)
	}
	wire, err := invite.Decode(invitation.Text, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	record, err := addressbook.Verify(wire, time.Now())
	if err != nil || len(record.Roles) != 1 || record.Roles[0] != "rendezvous" {
		t.Fatal("shared invitation lost the actual published role", record.Roles, err)
	}
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		request, err := http.NewRequestWithContext(t.Context(), method, app.URL+"/_beacon/api/network/lighthouse", nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		body, readErr := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if readErr != nil || response.StatusCode != http.StatusForbidden || response.Header.Get("Cache-Control") != "no-store" || bytes.Contains(body, []byte(`"enabled"`)) {
			t.Fatal("public request exposed private lighthouse state", method, response.StatusCode, string(body), readErr)
		}
	}
	stopped := call("stop")
	if stopped.Enabled || stopped.Active {
		t.Fatal("stop did not revoke the exact public role", stopped)
	}
	wait("role owner did not join and restore ordinary admission", func(f lighthouseCommandFacts) bool { return f.Available && !f.Active && f.ConnectionLimit == 32 })
	after, err := os.ReadFile(app.Config)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("session role wrote saved exposure settings", err)
	}
}

func TestLighthouseCommandRefusesAmbiguousConsentBeforeReadingState(t *testing.T) {
	for _, args := range [][]string{{"start"}, {"start", "--role", "rendezvous"}, {"start", "--role", "mailbox", "--confirm", "true"}, {"start", "--role", "rendezvous", "--confirm", "true"}, {"stop", "--role", "unknown"}, {"status", "--confirm", "rendezvous"}, {"unknown"}} {
		var out, diagnostic bytes.Buffer
		args = append(append([]string{"lighthouse"}, args...), "--state", filepath.Join(t.TempDir(), "missing.json"))
		if code := areaCommand("network", args, &out, &diagnostic); code != 2 || out.Len() != 0 {
			t.Fatal("ambiguous action reached app state or granted permission", args, code, out.String(), diagnostic.String())
		}
	}
}

func TestLighthouseCommandControlsActualRolesSeparatelyInOneAppSession(t *testing.T) {
	app := startPathApplication(t)
	before, err := os.ReadFile(app.Config)
	if err != nil {
		t.Fatal(err)
	}
	call := func(args ...string) lighthouseCommandFacts {
		t.Helper()
		var out, diagnostic bytes.Buffer
		if code := areaCommand("network", append(append([]string{"lighthouse"}, args...), "--state", app.State), &out, &diagnostic); code != 0 {
			t.Fatal(code, diagnostic.String())
		}
		var facts lighthouseCommandFacts
		if err := json.Unmarshal(out.Bytes(), &facts); err != nil {
			t.Fatal(err)
		}
		return facts
	}
	wait := func(roles ...string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			facts := call("status")
			if facts.Available && slices.Equal(facts.Roles, roles) && slices.Equal(facts.ActiveRoles, roles) && facts.Active == (len(roles) > 0) && facts.ConnectionLimit == map[bool]int{true: 512, false: 32}[len(roles) > 0] {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal("requested roles did not become real installed services", facts)
			}
			time.Sleep(time.Millisecond)
		}
	}
	wait()
	call("start", "--role", "observation", "--confirm", "observation")
	wait("observation")
	call("start", "--role", "rendezvous", "--confirm", "rendezvous")
	wait("observation", "rendezvous")
	call("start", "--role", "relay", "--confirm", "relay")
	wait("observation", "relay", "rendezvous")
	call("start", "--role", "mailbox", "--confirm", "mailbox")
	wait("mailbox", "observation", "relay", "rendezvous")
	call("stop", "--role", "mailbox")
	wait("observation", "relay", "rendezvous")
	call("stop", "--role", "observation")
	wait("relay", "rendezvous")
	call("stop", "--role", "relay")
	wait("rendezvous")
	call("stop")
	wait()
	if after, err := os.ReadFile(app.Config); err != nil || !bytes.Equal(before, after) {
		t.Fatal("per-role session actions saved exposure configuration", err)
	}
}
