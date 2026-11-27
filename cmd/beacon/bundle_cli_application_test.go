package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/invite"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

func TestBundleCLIProcess(_ *testing.T) {
	if os.Getenv("BEACON_TEST_BUNDLE_CLI") != "1" {
		return
	}
	for index, argument := range os.Args {
		if argument == "--" {
			os.Exit(run(os.Args[index+1:], os.Stdout, os.Stderr))
		}
	}
	os.Exit(2)
}

func TestBundleCLITransfersRealMessagesAndContactsWithExclusiveFiles(t *testing.T) {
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
	for _, api := range []*localAPI{apiA, apiB} {
		waitSeedApplication(t, api)
		if err := api.post(t.Context(), "/_beacon/api/network/paths", map[string]string{"mode": "internet"}); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(5 * time.Second)
		for {
			var paths dashboard.DeliveryPaths
			if err := api.get(t.Context(), "/_beacon/api/network/paths", &paths); err != nil {
				t.Fatal(err)
			}
			if paths.Policy.Mode == "internet" && !paths.LAN.Running {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("LAN transport did not stop")
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	var peopleA, peopleB dashboard.PeopleSnapshot
	if err := apiA.get(t.Context(), "/_beacon/api/people", &peopleA); err != nil {
		t.Fatal(err)
	}
	if err := apiB.get(t.Context(), "/_beacon/api/people", &peopleB); err != nil {
		t.Fatal(err)
	}
	readContacts := func(api *localAPI) []dashboard.Contact {
		t.Helper()
		var result struct {
			Contacts []dashboard.Contact `json:"contacts"`
		}
		if err := api.get(t.Context(), "/_beacon/api/contacts", &result); err != nil {
			t.Fatal(err)
		}
		return result.Contacts
	}
	var contactKeys []string
	for index := range 2 {
		id, err := identity.Open(filepath.Join(t.TempDir(), "contact.key"))
		if err != nil {
			t.Fatal(err)
		}
		now := time.Now()
		record, err := addressbook.Sign(t.Context(), id, addressbook.Record{PublicKey: id.NostrPublicKey().Hex(), PeerID: id.PeerID().String(), Addresses: []string{"/ip4/192.168.1.7/tcp/4001/p2p/" + id.PeerID().String()}, Roles: []string{}, IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix()}, now)
		if err != nil {
			t.Fatal(err)
		}
		qr, err := invite.EncodeQR(record, now)
		if err != nil {
			t.Fatal(err)
		}
		contactKeys = append(contactKeys, id.NostrPublicKey().Hex())
		if code, wire := bundleOperatorRequest(t, apiA, "POST", "/_beacon/api/contacts/accept", map[string]string{"invite": qr, "petname": "source-only private name " + strconv.Itoa(index)}, true); code != 204 {
			t.Fatal("source contact acceptance", code, string(wire))
		}
		for _, contact := range readContacts(apiA) {
			if contact.PublicKey == id.NostrPublicKey().Hex() {
				if code, wire := bundleOperatorRequest(t, apiA, "POST", "/_beacon/api/contacts/verify", map[string]any{"public_key": contact.PublicKey, "safety_number": contact.SafetyNumber, "confirmed": true}, true); code != 204 {
					t.Fatal("fixture source comparison", code, string(wire))
				}
			}
		}
		if index == 1 {
			if code, wire := bundleOperatorRequest(t, apiB, "POST", "/_beacon/api/contacts/accept", map[string]string{"invite": qr, "petname": "recipient-owned name"}, true); code != 204 {
				t.Fatal("recipient contact acceptance", code, string(wire))
			}
		}
	}
	const body = "the actual bundle CLI carries this isolated message"
	if code, wire := bundleOperatorRequest(t, apiA, "POST", "/_beacon/api/messages", map[string]string{"recipient": peopleB.Identity.PublicKey, "body": body}, true); code != 202 {
		t.Fatal("message queue", code, string(wire))
	}
	const passphrase = "  public subprocess input fixture \n" // #nosec G101 -- Public fixture with meaningful exact whitespace, never installation key material.
	commandInput := passphrase
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	command := func(state string, arguments ...string) (int, bundleCommandStatus) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		args := append([]string{"-test.run=^TestBundleCLIProcess$", "--", "bundle", "--state", state}, arguments...)
		// #nosec G204 -- This exact test executable runs controlled argv; no shell or secret argument.
		cmd := exec.CommandContext(ctx, executable, args...)
		cmd.Env = append(os.Environ(), "BEACON_TEST_BUNDLE_CLI=1")
		cmd.Stdin = strings.NewReader(commandInput)
		var output, diagnostic bytes.Buffer
		cmd.Stdout, cmd.Stderr = &output, &diagnostic
		err := cmd.Run()
		if strings.Contains(output.String()+diagnostic.String(), strings.TrimSpace(passphrase)) || strings.Contains(output.String()+diagnostic.String(), commandInput) {
			t.Fatal("CLI exposed its input")
		}
		code := 0
		if err != nil {
			var exited *exec.ExitError
			if errors.As(err, &exited) {
				code = exited.ExitCode()
			} else {
				t.Fatal(err)
			}
		}
		var status bundleCommandStatus
		if (code == 0 || output.Len() > 0) && json.Unmarshal(output.Bytes(), &status) != nil {
			t.Fatal("CLI did not return one JSON status", output.String(), diagnostic.String())
		}
		if code != 0 {
			t.Logf("expected-or-diagnostic CLI exit %d: %s", code, diagnostic.String())
		}
		return code, status
	}
	usb := t.TempDir()
	usbRoot, err := os.OpenRoot(usb)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = usbRoot.Close() }()
	sequence := 0
	export := func(state string) (string, bundleCommandStatus) {
		t.Helper()
		sequence++
		path := filepath.Join(usb, "bundle-"+strconv.Itoa(sequence)+".age")
		code, status := command(state, "export", path, "--messages", "--address-book", "--passphrase-stdin")
		if code != 0 || status.State != "completed" || !status.Result.Saved {
			t.Fatal("CLI export", code, status)
		}
		wire, err := usbRoot.ReadFile(filepath.Base(path))
		if err != nil || !bytes.HasPrefix(wire, []byte("age-encryption.org/v1\n")) || bytes.Contains(wire, []byte(body)) {
			t.Fatal("published CLI file lost encryption", err)
		}
		return path, status
	}
	importFile := func(state, path string) bundleCommandStatus {
		t.Helper()
		before, err := usbRoot.ReadFile(filepath.Base(path))
		if err != nil {
			t.Fatal(err)
		}
		code, status := command(state, "import", path, "--passphrase-stdin")
		if code != 0 || status.State != "completed" {
			t.Fatal("CLI import", code, status)
		}
		after, err := usbRoot.ReadFile(filepath.Base(path))
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("import changed user input", err)
		}
		return status
	}
	file, exported := export(a.State)
	before, err := usbRoot.ReadFile(filepath.Base(file))
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := command(a.State, "export", file, "--messages", "--passphrase-stdin"); code == 0 {
		t.Fatal("existing destination was replaced")
	}
	after, err := usbRoot.ReadFile(filepath.Base(file))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("exclusive destination changed", err)
	}
	if code, current := command(a.State, "status"); code != 0 || current.ID != exported.ID {
		t.Fatal("current job recovery", code, current)
	}
	var messages struct {
		Messages []dashboard.Message `json:"messages"`
	}
	if err := apiA.get(t.Context(), "/_beacon/api/messages?peer="+peopleB.Identity.PublicKey, &messages); err != nil || len(messages.Messages) != 1 || messages.Messages[0].Status != "queued" {
		t.Fatal("writing a CLI file fabricated delivery", messages, err)
	}
	commandInput = "wrong public subprocess fixture input"
	if code, failed := command(b.State, "import", file, "--passphrase-stdin"); code != 1 || failed.State != "failed" || failed.Result.Events.Processed != 0 || failed.Result.Contacts.Contacts != 0 {
		t.Fatal("wrong passphrase did not retain truthful failure", code, failed)
	}
	commandInput = passphrase
	imported := importFile(b.State, file)
	if imported.Result.Events.Processed != 1 || imported.Result.Contacts.Contacts != 1 {
		t.Fatal("CLI failed real owner work", imported.Result)
	}
	contacts := readContacts(apiB)
	if len(contacts) != 2 {
		t.Fatal("book did not merge", contacts)
	}
	for _, contact := range contacts {
		if contact.Verified || contact.PublicKey == contactKeys[0] && contact.Name != "" || contact.PublicKey == contactKeys[1] && contact.Name != "recipient-owned name" {
			t.Fatal("source-local trust or names crossed the file", contact)
		}
	}
	replay := importFile(b.State, file)
	if !replay.Result.AlreadyImported || !replay.Result.Events.AlreadyApplied || replay.Result.Contacts.Contacts != 0 {
		t.Fatal("CLI replay mutated owner work", replay.Result)
	}
	for _, pair := range [][2]string{{b.State, a.State}, {a.State, b.State}, {b.State, a.State}} {
		path, _ := export(pair[0])
		importFile(pair[1], path)
	}
	if err := apiA.get(t.Context(), "/_beacon/api/messages?peer="+peopleB.Identity.PublicKey, &messages); err != nil || len(messages.Messages) != 1 || messages.Messages[0].Status != "delivered" || messages.Messages[0].FirstPath != "bundle" {
		t.Fatal("CLI exchange lacks device confirmation", messages, err)
	}
	for _, state := range []string{a.State, b.State} {
		_, status := export(state)
		if status.Result.Packets != 0 {
			t.Fatal("CLI exchanges retained pending work", status.Result)
		}
	}
	directory, err := usbRoot.Open(".")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = directory.Close() }()
	entries, err := directory.ReadDir(-1)
	if err != nil || len(entries) != sequence {
		t.Fatal("publication left temporary or extra files", entries, err)
	}
}
