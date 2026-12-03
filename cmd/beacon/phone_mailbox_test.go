package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
	"github.com/tanzir71/beacon/internal/ui/phone"
)

// One real three-application mailbox flow, retaining the production exchange
// window and recovery clocks. Phones never receive desktop/operator authority.
func TestPhoneMailboxApplicationSmoke(t *testing.T) {
	cautious := func(value *config.Config) {
		value.Messages.DeliveryMode = "beacon"
		value.Safety.Cautious, value.Safety.MailboxOnly = true, true
	}
	a := startPathApplicationConfigured(t, t.TempDir(), cautious)
	c := startPathApplicationConfigured(t, t.TempDir(), cautious)
	b := startPathApplication(t)
	cli := func(app pathApplication, area string, args ...string) []byte {
		t.Helper()
		var out, diagnostic bytes.Buffer
		if code := areaCommand(area, append(args, "--state", app.State), &out, &diagnostic); code != 0 {
			t.Fatal(area, args, code, diagnostic.String())
		}
		return out.Bytes()
	}
	wait := func(limit time.Duration, condition func() bool) {
		t.Helper()
		deadline := time.Now().Add(limit)
		for !condition() {
			if time.Now().After(deadline) {
				t.Fatal("phone mailbox flow timed out")
			}
			time.Sleep(250 * time.Millisecond)
		}
	}
	join := func(app pathApplication, name string) (*http.Client, string, events.PhoneSession) {
		t.Helper()
		invitation := phoneInvitation(t, app)
		address, err := url.Parse(invitation.Text)
		if err != nil {
			t.Fatal(err)
		}
		fragment, err := url.ParseQuery(address.Fragment)
		if err != nil {
			t.Fatal(err)
		}
		base := address.Scheme + "://" + address.Host + phone.Prefix
		client := phoneClient()
		t.Cleanup(client.CloseIdleConnections)
		code, wire, _ := phoneRequest(t, client, "POST", base+"api/join", map[string]string{"token": fragment.Get("join"), "name": name}, "")
		var session events.PhoneSession
		if code != http.StatusCreated || json.Unmarshal(wire, &session) != nil || len(session.Guest.PublicKey) != 64 || session.Credential != "" {
			t.Fatal("phone join", code, string(wire))
		}
		return client, base, session
	}
	aClient, aBase, aPhone := join(a, "Mailbox sender")
	cClient, cBase, cPhone := join(c, "Mailbox recipient")
	wait(5*time.Second, func() bool {
		var facts lighthouseCommandFacts
		_ = json.Unmarshal(cli(b, "network", "lighthouse", "status"), &facts)
		return facts.Available
	})
	cli(b, "network", "lighthouse", "start", "--role", "mailbox", "--confirm", "mailbox")
	wait(5*time.Second, func() bool {
		var facts lighthouseCommandFacts
		_ = json.Unmarshal(cli(b, "network", "lighthouse", "status"), &facts)
		return slices.Contains(facts.ActiveRoles, "mailbox")
	})
	var invitation struct {
		Text string `json:"text"`
	}
	var identity struct {
		PublicKey string `json:"public_key"`
	}
	if json.Unmarshal(cli(b, "people", "invite"), &invitation) != nil || invitation.Text == "" || json.Unmarshal(cli(b, "people", "identity"), &identity) != nil {
		t.Fatal("mailbox introduction")
	}
	connect := func(app pathApplication) {
		t.Helper()
		cli(app, "people", "accept", "--invite", invitation.Text, "--name", "Phone mailbox")
		wait(10*time.Second, func() bool {
			var people struct {
				People []dashboard.Person `json:"people"`
			}
			_ = json.Unmarshal(cli(app, "people", "list"), &people)
			return slices.ContainsFunc(people.People, func(person dashboard.Person) bool { return person.ID == identity.PublicKey && person.Reachable })
		})
	}
	read := func(client *http.Client, base, peer string) []events.Message {
		t.Helper()
		code, wire, _ := phoneRequest(t, client, "GET", base+"api/messages?peer="+peer, nil, "")
		var value struct {
			Messages []events.Message `json:"messages"`
		}
		if code != http.StatusOK || json.Unmarshal(wire, &value) != nil {
			t.Fatal("phone messages", code, string(wire))
		}
		return value.Messages
	}
	connect(a)
	body := "phone delivery through a retained encrypted mailbox copy"
	code, wire, _ := phoneRequest(t, aClient, "POST", aBase+"api/messages", map[string]string{"recipient": cPhone.Guest.PublicKey, "body": body}, aPhone.CSRFToken)
	if code != http.StatusCreated {
		t.Fatal("phone send", code, string(wire))
	}
	wait(15*time.Second, func() bool {
		messages := read(aClient, aBase, cPhone.Guest.PublicKey)
		return len(messages) == 1 && messages[0].Status == "in_mailbox" && messages[0].Mailbox == identity.PublicKey
	})
	t.Log("phone sender has the mailbox's signed commitment; recipient has no mailbox connection yet")
	connect(c)
	wait(15*time.Second, func() bool {
		messages := read(cClient, cBase, aPhone.Guest.PublicKey)
		return len(messages) == 1 && messages[0].From == aPhone.Guest.PublicKey && messages[0].To == cPhone.Guest.PublicKey && messages[0].Body == body
	})
	t.Log("held recipient phone committed the original; awaiting signed receipt under the unchanged mailbox quota")
	wait(105*time.Second, func() bool {
		messages := read(aClient, aBase, cPhone.Guest.PublicKey)
		return len(messages) == 1 && messages[0].Status == "delivered" && messages[0].FirstPath == events.PathBeaconMailbox && slices.ContainsFunc(messages[0].Receipts, func(receipt events.DeviceReceipt) bool { return receipt.Kind == events.PathBeaconMailbox })
	})
	for _, pair := range []struct {
		app  pathApplication
		peer string
	}{{a, cPhone.Guest.PublicKey}, {c, aPhone.Guest.PublicKey}} {
		var value struct {
			Messages []dashboard.Message `json:"messages"`
		}
		if json.Unmarshal(cli(pair.app, "messages", "list", "--peer", pair.peer), &value) != nil || len(value.Messages) != 0 {
			t.Fatal("phone conversation appeared in desktop inbox", value)
		}
		var paths dashboard.DeliveryPaths
		if json.Unmarshal(cli(pair.app, "network", "paths"), &paths) != nil || paths.Dialing == nil || paths.Dialing.Counts.LANDiscovery != 0 || paths.Dialing.Counts.Explicit != 0 {
			t.Fatal("cautious phone delivery used ordinary contact dialing", paths)
		}
	}
	t.Log("phone sender verified a recipient-signed Beacon mailbox arrival; desktop inboxes remain isolated")
}
