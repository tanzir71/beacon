package events

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"fiatjaf.com/nostr"
)

func TestOfflineAttachmentPrivacyAndResumeSmoke(t *testing.T) {
	ctx := t.Context()
	a, b, other := newIdentity(t), newIdentity(t), newIdentity(t)
	sender := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "sender.db")})
	receiver := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "receiver.db")})
	start(t, sender)
	start(t, receiver)
	data := make([]byte, 3*AttachmentChunkBytes+21)
	for index := range data {
		data[index] = byte(index*17 + index/AttachmentChunkBytes)
	}
	ref, err := sender.StageAttachment(ctx, "private-a.bin", data)
	if err != nil {
		t.Fatal(err)
	}
	message, err := sender.SendAttachments(ctx, b.NostrPublicKey().Hex(), "", []Attachment{ref})
	if err != nil {
		t.Fatal(err)
	}
	private, err := sender.StageAttachment(ctx, "other-recipient.bin", []byte("a different recipient's secret file"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sender.SendAttachments(ctx, other.NostrPublicKey().Hex(), "", []Attachment{private}); err != nil {
		t.Fatal(err)
	}
	snapshot, err := sender.OfflineSnapshot(ctx)
	if err != nil || len(snapshot.AttachmentFiles) != 2 || snapshot.MissingAttachments != 0 {
		t.Fatal("snapshot", err)
	}
	if result, err := receiver.ImportOffline(ctx, offlineTestID(40), snapshot.CiphertextEvents); err != nil || !result.Completed {
		t.Fatal("originals", err)
	}
	files, err := decodeOfflineAttachmentFiles(snapshot.AttachmentFiles)
	if err != nil {
		t.Fatal(err)
	}
	addressed := func(file offlineAttachmentFile) bool {
		var wrap nostr.Event
		if json.Unmarshal(file.Keys[0], &wrap) != nil {
			t.Fatal("invalid key gift wrap")
		}
		return hasRecipient(wrap.Tags, b.NostrPublicKey())
	}
	corrupt := make([][]byte, len(files))
	for index, file := range files {
		if addressed(file) {
			// A valid manifest and first chunk commit; the next chunk fails MAC.
			chunk := []byte(file.Chunks[1])
			if chunk[50] == 'A' {
				chunk[50] = 'B'
			} else {
				chunk[50] = 'A'
			}
			file.Chunks[1] = string(chunk)
		}
		corrupt[index], _ = json.Marshal(file)
	}
	if _, err := receiver.ImportOfflineAttachments(ctx, corrupt); !errors.Is(err, ErrAttachment) {
		t.Fatal("tampered addressed bytes accepted", err)
	}
	if _, err := receiver.ReadAttachment(ctx, message.ID, ref.ID); !errors.Is(err, ErrAttachmentMissing) {
		t.Fatal("partial file was complete", err)
	}
	inv, scope, release, err := receiver.acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	prefix, err := receiver.attachmentChunk(scope, inv.db, attachmentHash(data[:AttachmentChunkBytes]), AttachmentChunkBytes)
	release()
	if err != nil || !bytes.Equal(prefix, data[:AttachmentChunkBytes]) {
		t.Fatal("verified prefix was not retained", err)
	}
	result, err := receiver.ImportOfflineAttachments(ctx, snapshot.AttachmentFiles)
	if err != nil || result.Files != 1 || result.Skipped != 1 || result.Bytes != int64(len(data)) {
		t.Fatal("resume/recipient isolation", result, err)
	}
	got, err := receiver.ReadAttachment(ctx, message.ID, ref.ID)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("resumed bytes differ", err)
	}
	storage, err := receiver.AttachmentStorage(ctx)
	if err != nil || storage.Files != 1 || storage.Bytes != int64(len(data)) {
		t.Fatal("other recipient's file entered this store", storage.Files, storage.Bytes, err)
	}
	if _, err := receiver.ImportOfflineAttachments(ctx, snapshot.AttachmentFiles); err != nil {
		t.Fatal("idempotent retry", err)
	}
	// A transfer ID cannot be relabelled independently of its encrypted grants.
	for index, file := range files {
		if addressed(file) {
			file.ID = strings.Repeat("a", 64)
			wire, _ := json.Marshal(file)
			if _, err := receiver.ImportOfflineAttachments(ctx, [][]byte{wire}); !errors.Is(err, ErrAttachment) {
				t.Fatal("relabelled key grant accepted", index, err)
			}
		}
	}
	if err := sender.ClearAttachments(ctx); err != nil {
		t.Fatal(err)
	}
	missing, err := sender.OfflineSnapshot(ctx)
	if err != nil || len(missing.CiphertextEvents) != 2 || len(missing.AttachmentFiles) != 0 || missing.MissingAttachments != 2 {
		t.Fatal("cleared files hid messages or availability", missing.MissingAttachments, err)
	}
}
