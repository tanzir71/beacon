package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/tanzir71/beacon/internal/bundle"
	"github.com/tanzir71/beacon/internal/events"
)

func TestPhoneEncryptedBundleRoundTripSmoke(t *testing.T) {
	a, b := newBundleRuntimeFixture(t), newBundleRuntimeFixture(t)
	join := func(node offlineIntegrationNode, name string) events.PhoneSession {
		invitation, err := node.IssuePhoneInvite(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		phone, err := node.JoinPhone(t.Context(), invitation.Token, name)
		if err != nil {
			t.Fatal(err)
		}
		return phone
	}
	first, second := join(a.node, "Private offline phone A"), join(b.node, "Private offline phone B")
	aKey := a.node.id.NostrPublicKey().Hex()
	data := make([]byte, 4*events.AttachmentChunkBytes+317)
	for index := range data {
		data[index] = byte(index*13 + index/events.AttachmentChunkBytes)
	}
	copy(data, []byte("private offline phone file bytes and filename stay recipient encrypted"))
	ref, err := a.node.PhoneStageAttachment(t.Context(), first.Credential, first.CSRFToken, "private-offline-phone.bin", data)
	if err != nil {
		t.Fatal(err)
	}
	sent, err := a.node.PhoneSendAttachments(t.Context(), first.Credential, first.CSRFToken, second.Guest.PublicKey, "phone ciphertext crosses an isolated USB handover", []events.Attachment{ref})
	if err != nil {
		t.Fatal(err)
	}
	desktopRef, err := a.node.StageAttachment(t.Context(), "private-desktop-copy.bin", data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.node.SendAttachments(t.Context(), second.Guest.PublicKey, "desktop ciphertext to another host's phone", []events.Attachment{desktopRef}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.node.PhoneSend(t.Context(), second.Credential, second.CSRFToken, aKey, "phone ciphertext to the isolated desktop"); err != nil {
		t.Fatal(err)
	}
	const passphrase = "phone offline smoke passphrase, public fixture" // #nosec G101 -- Public fixture, not an installation credential.
	transfer := func(from, to bundleRuntimeFixture, wantPackets int) string {
		id, err := from.ExportBundle(t.Context(), BundleExportRequest{Messages: true, Passphrase: passphrase})
		if err != nil {
			t.Fatal(err)
		}
		exported := awaitBundleJob(t, from.Runtime, id.ID)
		if exported.Result.Packets != wantPackets {
			t.Fatal("complete actor snapshot", exported.Result.Packets, wantPackets)
		}
		file := bundleJobFile(t, from.Runtime, id.ID)
		verified, err := bundle.ImportEncrypted(t.Context(), file, filepath.Join(t.TempDir(), "cache"), passphrase)
		if err != nil {
			t.Fatal(err)
		}
		if len(verified.HostedIdentities) == 0 {
			t.Fatal("phone host bindings omitted")
		}
		if from.node.id == a.node.id && wantPackets == 2 {
			if len(verified.AttachmentFiles) != 1 {
				t.Fatal("same content duplicated across root/phone authors", len(verified.AttachmentFiles))
			}
			for _, file := range verified.AttachmentFiles {
				if bytes.Contains(file, data[:128]) || bytes.Contains(file, []byte(ref.Name)) || bytes.Contains(file, []byte(desktopRef.Name)) || bytes.Contains(file, []byte(first.Guest.PublicKey)) || bytes.Contains(file, []byte(aKey)) {
					t.Fatal("courier-readable file bytes, filename or author")
				}
			}
		}
		for _, secret := range []string{first.Credential, first.CSRFToken, first.Guest.Name, second.Credential, second.CSRFToken, second.Guest.Name} {
			if bytes.Contains(verified.HostedIdentities, []byte(secret)) {
				t.Fatal("phone private profile/session serialized")
			}
		}
		for _, name := range []string{"hosted-identities.json", "delivery-proofs.json"} {
			if _, err := os.Stat(filepath.Join(verified.Directory, name)); !os.IsNotExist(err) {
				t.Fatal("private metadata cached", name, err)
			}
		}
		// The real root job must still re-validate/apply transient metadata on
		// both first import and cache hits, independent of this inspection cache.
		id, err = to.ImportBundle(t.Context(), BundleImportRequest{ArchivePath: file, Passphrase: passphrase})
		if err != nil {
			t.Fatal(err)
		}
		awaitBundleJob(t, to.Runtime, id.ID)
		actor := first.Guest.PublicKey
		if from.node.id == b.node.id {
			actor = second.Guest.PublicKey
		}
		host, known, err := to.node.HostedHost(t.Context(), actor)
		if err != nil || !known || host != from.node.id.NostrPublicKey().Hex() {
			t.Fatal("root job omitted endorsed phone return route", host, known, err)
		}
		return file
	}
	firstFile := transfer(a, b, 2)
	opened, err := b.node.PhoneOpenAttachment(t.Context(), second.Credential, second.CSRFToken, sent.ID, ref.ID)
	if err != nil {
		t.Fatal("offline bytes not applied to actual phone", err)
	}
	if !bytes.Equal(opened.Data, data) || opened.File.Name != ref.Name {
		t.Fatal("offline phone file differs")
	}
	opened.Close()
	// A passphrase-aware courier applies neither message nor attachment content.
	courier := newBundleRuntimeFixture(t)
	job, err := courier.ImportBundle(t.Context(), BundleImportRequest{ArchivePath: firstFile, Passphrase: passphrase})
	if err != nil {
		t.Fatal(err)
	}
	courierResult := awaitBundleJob(t, courier.Runtime, job.ID)
	storage, err := courier.node.AttachmentStorage(t.Context())
	if err != nil || courierResult.Result.Attachments.Files != 0 || storage.Bytes != 0 {
		t.Fatal("courier acquired private file bytes", err)
	}
	incoming, err := b.node.PhoneMessages(t.Context(), second.Credential, first.Guest.PublicKey)
	if err != nil || len(incoming) != 1 || incoming[0].From != first.Guest.PublicKey || incoming[0].Path != string(events.PathBundle) {
		t.Fatal("phone's isolated inbox", incoming, err)
	}
	transfer(b, a, 3)
	if err := a.Services().Stop("events"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return !a.node.Ready() })
	if err := a.Services().Start("events"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, a.node.Ready)
	outgoing, err := a.node.PhoneMessages(t.Context(), first.Credential, second.Guest.PublicKey)
	if err != nil || len(outgoing) != 1 || outgoing[0].Status != "delivered" || outgoing[0].FirstPath != events.PathBundle || outgoing[0].Path != string(events.PathBundle) {
		t.Fatal("phone's SDK USB receipt", outgoing, err)
	}
	root, err := a.node.Messages(t.Context(), second.Guest.PublicKey)
	if err != nil || len(root) != 2 || !slices.ContainsFunc(root, func(m events.Message) bool {
		return m.From == aKey && m.Status == "delivered" && m.Path == string(events.PathBundle)
	}) {
		t.Fatal("desktop/phone evidence", root, err)
	}
	transfer(a, b, 3)
	transfer(b, a, 1)
	transfer(a, b, 0)
	for _, node := range []offlineIntegrationNode{a.node, b.node} {
		if packets, err := node.OfflineEvents(t.Context()); err != nil || len(packets) != 0 {
			t.Fatal("pending actor work not retired", len(packets), err)
		}
	}
	before, err := b.node.ExportOfflineProofs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := b.node.PhoneClearAttachments(t.Context(), second.Credential, second.CSRFToken); err != nil {
		t.Fatal(err)
	}
	id, err := b.ImportBundle(t.Context(), BundleImportRequest{ArchivePath: firstFile, Passphrase: passphrase})
	if err != nil {
		t.Fatal(err)
	}
	replayed := awaitBundleJob(t, b.Runtime, id.ID)
	if !replayed.Result.AlreadyImported || !replayed.Result.Events.AlreadyApplied || replayed.Result.Events.Processed != 0 {
		t.Fatal("replay reapplied phone work", replayed.Result)
	}
	opened, err = b.node.PhoneOpenAttachment(t.Context(), second.Credential, second.CSRFToken, sent.ID, ref.ID)
	if err != nil {
		t.Fatal("cached archive did not restore independently cleared file", err)
	}
	if !bytes.Equal(opened.Data, data) {
		t.Fatal("cached archive restored different bytes")
	}
	opened.Close()
	after, err := b.node.ExportOfflineProofs(t.Context())
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("replay changed passive proofs", err)
	}
	incoming, err = b.node.PhoneMessages(t.Context(), second.Credential, first.Guest.PublicKey)
	if err != nil || len(incoming) != 1 {
		t.Fatal("replay duplicated phone message", incoming, err)
	}
	if root, err := b.node.Messages(t.Context(), first.Guest.PublicKey); err != nil || len(root) != 0 {
		t.Fatal("phone message leaked into host's inbox", root, err)
	}
	// Whole owner-produced metadata is JSON public signed events, never keys.
	metadata, err := a.node.ExportOfflineHosted(t.Context())
	if err != nil || !json.Valid(metadata) {
		t.Fatal("hosted metadata", err)
	}
}
