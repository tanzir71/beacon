package events

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPhoneAttachmentIdentitySmoke(t *testing.T) {
	ctx := t.Context()
	a, b, stranger := newIdentity(t), newIdentity(t), newIdentity(t)
	sender := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "sender.db")})
	start(t, sender)
	author, otherAuthor := joinMessagePhone(t, sender, "Author"), joinMessagePhone(t, sender, "Other author")
	data := make([]byte, 2*AttachmentChunkBytes+41)
	for index := range data {
		data[index] = byte(index*7 + index/AttachmentChunkBytes)
	}
	ref, err := sender.PhoneStageAttachment(ctx, author.Credential, author.CSRFToken, "phone.bin", data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sender.SendAttachments(ctx, b.NostrPublicKey().Hex(), "", []Attachment{ref}); !errors.Is(err, ErrAttachmentMissing) {
		t.Fatal("desktop borrowed a phone file", err)
	}
	if _, err := sender.PhoneSendAttachments(ctx, otherAuthor.Credential, otherAuthor.CSRFToken, b.NostrPublicKey().Hex(), "", []Attachment{ref}); !errors.Is(err, ErrAttachmentMissing) {
		t.Fatal("different phone borrowed staging", err)
	}
	local, err := sender.PhoneSendAttachments(ctx, author.Credential, author.CSRFToken, a.NostrPublicKey().Hex(), "", []Attachment{ref})
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool {
		list, err := sender.Messages(ctx, author.Guest.PublicKey)
		return err == nil && len(list) == 1
	})
	if err := sender.FetchAttachment(ctx, local.ID, ref.ID); err != nil {
		t.Fatal("on-computer phone file", err)
	}
	got, err := sender.ReadAttachment(ctx, local.ID, ref.ID)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("on-computer bytes", err)
	}
	blocked := make(chan struct{})
	var block, paused atomic.Bool
	var captured *http.Request
	first := attachmentHash(data[:AttachmentChunkBytes])
	receiver := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "receiver.db"), AttachmentRoundTrip: func(ctx context.Context, target string, request *http.Request) (*http.Response, error) {
		if target != a.NostrPublicKey().Hex() {
			t.Error("phone file bypassed its signed host hint")
		}
		if captured == nil {
			captured = request.Clone(ctx)
		}
		object := request.URL.Path[strings.LastIndexByte(request.URL.Path, '/')+1:]
		if block.Load() && object != "manifest" && object != first && paused.CompareAndSwap(false, true) {
			close(blocked)
			<-ctx.Done()
			return nil, ctx.Err()
		}
		response := httptest.NewRecorder()
		sender.ServeAttachment(ctx, b.NostrPublicKey().Hex(), response, request)
		return response.Result(), nil
	}})
	start(t, receiver)
	recipient, otherRecipient := joinMessagePhone(t, receiver, "Recipient"), joinMessagePhone(t, receiver, "Other recipient")
	message, err := sender.PhoneSendAttachments(ctx, author.Credential, author.CSRFToken, recipient.Guest.PublicKey, "", []Attachment{ref})
	if err != nil {
		t.Fatal(err)
	}
	invocation, op, release, err := sender.acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	key, err := sender.heldPhone(op, invocation.db, author.Guest.PublicKey)
	if err != nil {
		release()
		t.Fatal(err)
	}
	entry, err := sender.phoneCodec(invocation, key).phoneEntry(op, invocation.db, author.Guest.PublicKey, message.ID)
	release()
	if err != nil {
		t.Fatal(err)
	}
	packet, err := sender.PrepareHosted(ctx, author.Guest.PublicKey, recipient.Guest.PublicKey, entry.payload)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := receiver.ReceiveHosted(ctx, PathBeacon, a.NostrPublicKey().Hex(), packet); err != nil {
		t.Fatal(err)
	}
	if _, err := receiver.PhoneStartAttachmentFetch(ctx, recipient.Credential, otherRecipient.CSRFToken, message.ID, ref.ID); !errors.Is(err, ErrPhoneSession) {
		t.Fatal("cross-session file mutation", err)
	}
	if _, err := receiver.PhoneStartAttachmentFetch(ctx, otherRecipient.Credential, otherRecipient.CSRFToken, message.ID, ref.ID); !errors.Is(err, ErrAttachmentMissing) {
		t.Fatal("phone selected another inbox", err)
	}
	if _, err := receiver.PhoneStartAttachmentFetch(ctx, recipient.Credential, recipient.CSRFToken, message.ID, ref.ID); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool {
		status, err := receiver.PhoneAttachmentStorage(ctx, recipient.Credential)
		return err == nil && status.Job != nil && status.Job.State == "complete"
	})
	read, err := receiver.PhoneOpenAttachment(ctx, recipient.Credential, recipient.CSRFToken, message.ID, ref.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	if !bytes.Equal(read.Data, data) || read.File.Name != ref.Name {
		t.Fatal("phone file differs")
	}
	if lease, err := receiver.PhoneOpenAttachment(ctx, otherRecipient.Credential, otherRecipient.CSRFToken, message.ID, ref.ID); !errors.Is(err, ErrAttachmentMissing) {
		if lease != nil {
			lease.Close()
		}
		t.Fatal("different phone read a private file", err)
	}
	for _, peer := range []string{b.NostrPublicKey().Hex(), stranger.NostrPublicKey().Hex()} {
		request := captured.Clone(ctx)
		if peer == b.NostrPublicKey().Hex() {
			request.Header.Del(AttachmentAccessHeader)
		}
		denied := httptest.NewRecorder()
		sender.ServeAttachment(ctx, peer, denied, request)
		if denied.Code != http.StatusNotFound {
			t.Fatal("bare/wrong secured host borrowed phone authority", denied.Code)
		}
	}
	if _, err := receiver.ReadAttachment(ctx, message.ID, ref.ID); !errors.Is(err, ErrAttachmentMissing) {
		t.Fatal("phone inbox leaked into desktop", err)
	}
	if err := receiver.PhoneClearAttachments(ctx, recipient.Credential, recipient.CSRFToken); err != nil {
		t.Fatal(err)
	}
	block.Store(true)
	if _, err := receiver.PhoneStartAttachmentFetch(ctx, recipient.Credential, recipient.CSRFToken, message.ID, ref.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case <-blocked:
	case <-time.After(3 * time.Second):
		t.Fatal("phone job did not reach its owned source")
	}
	status, err := receiver.PhoneAttachmentStorage(ctx, recipient.Credential)
	if err != nil || status.Job == nil {
		t.Fatal("phone job status", err)
	}
	if _, err := receiver.PhoneCancelAttachmentFetch(ctx, otherRecipient.Credential, otherRecipient.CSRFToken, status.Job.ID); !errors.Is(err, ErrAttachmentMissing) {
		t.Fatal("different phone stopped a private job", err)
	}
	if err := receiver.RevokePhoneSession(ctx, recipient.Credential, recipient.CSRFToken); err != nil {
		t.Fatal(err)
	}
	select {
	case <-read.Context.Done():
	case <-time.After(time.Second):
		t.Fatal("revoked download lease stayed live")
	}
	eventually(t, func() bool {
		receiver.mu.Lock()
		a := receiver.active
		receiver.mu.Unlock()
		a.attachmentJobMu.Lock()
		defer a.attachmentJobMu.Unlock()
		return a.attachmentJob != nil && a.attachmentJob.snapshot().State == "cancelled"
	})
	if _, err := receiver.PhoneAttachmentStorage(ctx, recipient.Credential); !errors.Is(err, ErrPhoneSession) {
		t.Fatal("revoked cookie retained file access", err)
	}
}
