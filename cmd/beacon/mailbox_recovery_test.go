package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

// One full production flow; native request/traffic windows are not shortened.
func TestAutomaticMailboxRecoveryApplicationSmoke(t *testing.T) {
	mailboxRecoveryApplicationSmoke(t, false)
}

func TestCautiousMailboxRecoveryApplicationSmoke(t *testing.T) {
	mailboxRecoveryApplicationSmoke(t, true)
}

func mailboxRecoveryApplicationSmoke(t *testing.T, cautious bool) {
	configure := func(value *config.Config) {
		if cautious {
			value.Messages.DeliveryMode = "beacon"
			value.Safety.Cautious = true
			value.Safety.MailboxOnly = true
		}
	}
	a, b := startPathApplicationConfigured(t, t.TempDir(), configure), startPathApplication(t)
	cDirectory := t.TempDir()
	cIdentity, err := identity.Open(filepath.Join(cDirectory, "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	cKey := cIdentity.NostrPublicKey().Hex()
	before, err := os.ReadFile(b.Config)
	if err != nil {
		t.Fatal(err)
	}
	cli := func(app pathApplication, area string, args ...string) []byte {
		t.Helper()
		var out, diagnostic bytes.Buffer
		if code := areaCommand(area, append(args, "--state", app.State), &out, &diagnostic); code != 0 {
			t.Fatal(area, args, code, diagnostic.String())
		}
		return out.Bytes()
	}
	identity := func(app pathApplication) string {
		t.Helper()
		var value struct {
			PublicKey string `json:"public_key"`
		}
		if err := json.Unmarshal(cli(app, "people", "identity"), &value); err != nil || value.PublicKey == "" {
			t.Fatal(value, err)
		}
		return value.PublicKey
	}
	aKey, bKey := identity(a), identity(b)
	wait := func(limit time.Duration, condition func() bool) {
		t.Helper()
		deadline := time.Now().Add(limit)
		for !condition() {
			if time.Now().After(deadline) {
				t.Log("sender messages:", string(cli(a, "messages", "list", "--peer", cKey)))
				t.Log("mailbox network:", string(cli(b, "network", "lighthouse", "status")))
				t.Fatal("mailbox flow timed out")
			}
			time.Sleep(250 * time.Millisecond)
		}
	}
	wait(5*time.Second, func() bool {
		var value lighthouseCommandFacts
		_ = json.Unmarshal(cli(b, "network", "lighthouse", "status"), &value)
		return value.Available
	})
	cli(b, "network", "lighthouse", "start", "--role", "mailbox", "--confirm", "mailbox")
	wait(5*time.Second, func() bool {
		var value lighthouseCommandFacts
		_ = json.Unmarshal(cli(b, "network", "lighthouse", "status"), &value)
		return slices.Contains(value.ActiveRoles, "mailbox")
	})
	var invitation struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(cli(b, "people", "invite"), &invitation); err != nil || invitation.Text == "" {
		t.Fatal(err)
	}
	connect := func(app pathApplication) {
		t.Helper()
		cli(app, "people", "accept", "--invite", invitation.Text, "--name", "Recovery mailbox")
		wait(10*time.Second, func() bool {
			var value struct {
				People []dashboard.Person `json:"people"`
			}
			_ = json.Unmarshal(cli(app, "people", "list"), &value)
			return slices.ContainsFunc(value.People, func(person dashboard.Person) bool { return person.ID == bKey && person.Reachable })
		})
	}
	list := func(app pathApplication, peer string) []dashboard.Message {
		t.Helper()
		var value struct {
			Messages []dashboard.Message `json:"messages"`
		}
		if err := json.Unmarshal(cli(app, "messages", "list", "--peer", peer), &value); err != nil {
			t.Fatal(err)
		}
		return value.Messages
	}
	connect(a)
	var sent dashboard.Message
	if err := json.Unmarshal(cli(a, "messages", "send", "--to", cKey, "--body", "recover this retained copy without a direct contact connection"), &sent); err != nil {
		t.Fatal(err)
	}
	wait(10*time.Second, func() bool {
		messages := list(a, cKey)
		return len(messages) == 1 && messages[0].Status == "in_mailbox" && messages[0].Mailbox == bKey
	})
	c := startPathApplicationConfigured(t, cDirectory, configure)
	connect(c)
	wait(10*time.Second, func() bool {
		messages := list(c, aKey)
		return len(messages) == 1 && messages[0].ID == sent.ID && messages[0].Status == "delivered" && messages[0].Path == "beacon"
	})
	t.Log("recipient is running and has committed the message; awaiting explicit mailbox arrival proof")
	wait(85*time.Second, func() bool {
		messages := list(a, cKey)
		return len(messages) == 1 && messages[0].Status == "delivered" && slices.ContainsFunc(messages[0].Receipts, func(receipt dashboard.MessageReceipt) bool { return receipt.Kind == "beacon-mailbox" })
	})
	t.Log("sender verified the recipient's signed confirmation of mailbox arrival")
	if cautious {
		messages := list(a, cKey)
		if messages[0].FirstPath != "beacon-mailbox" || len(messages[0].Paths) != 1 || messages[0].Paths[0].Kind != "beacon-mailbox" {
			t.Fatal("cautious delivery used a private path", messages)
		}
		for _, pair := range []struct {
			app     pathApplication
			contact string
		}{{a, cKey}, {c, aKey}} {
			var people struct {
				People []dashboard.Person `json:"people"`
			}
			_ = json.Unmarshal(cli(pair.app, "people", "list"), &people)
			if slices.ContainsFunc(people.People, func(person dashboard.Person) bool { return person.ID == pair.contact && person.Reachable }) {
				t.Fatal("cautious mode connected directly to a contact")
			}
			var paths dashboard.DeliveryPaths
			_ = json.Unmarshal(cli(pair.app, "network", "paths"), &paths)
			if paths.Dialing == nil || paths.Dialing.Counts.LANDiscovery != 0 || paths.Dialing.Counts.Explicit != 0 {
				t.Fatal("cautious mode used unintroduced LAN dialing", paths)
			}
		}
	}
	open := func(app pathApplication) *sql.DB {
		t.Helper()
		db, err := sql.Open("sqlite", filepath.Join(filepath.Dir(app.State), "messages.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		return db
	}
	bDB, cDB := open(b), open(c)
	lastRetained, lastPending := -1, -1
	// Concurrent direct/control lanes can leave several mailbox copies. Their
	// deletes use the unchanged shared four-request/minute exchange window.
	wait(180*time.Second, func() bool {
		var retained, pending int
		if bDB.QueryRowContext(t.Context(), "SELECT count(*) FROM mailbox_events").Scan(&retained) != nil {
			return false
		}
		if cDB.QueryRowContext(t.Context(), "SELECT coalesce(sum(pending),0) FROM receipt_outbox").Scan(&pending) != nil {
			return false
		}
		if retained != lastRetained || pending != lastPending {
			t.Logf("cleanup: retained copies=%d, pending receipt returns=%d", retained, pending)
			lastRetained, lastPending = retained, pending
		}
		return retained == 0 && pending == 0
	})
	if after, err := os.ReadFile(b.Config); err != nil || !bytes.Equal(before, after) {
		t.Fatal("session permission changed saved configuration", err)
	}
	t.Log("terminal proof retired the return; committed original/control copies were deleted")
}
