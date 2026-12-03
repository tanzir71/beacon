package events

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"testing"
	"time"
)

func TestHostedAttachmentCleanupSmoke(t *testing.T) {
	ctx := t.Context()
	root, peer := newIdentity(t), newIdentity(t)
	entered := make(chan struct{}, 1)
	host := NewService(Options{Identity: root, DatabasePath: filepath.Join(t.TempDir(), "host.db"), AttachmentRoundTrip: func(ctx context.Context, _ string, _ *http.Request) (*http.Response, error) {
		select {
		case entered <- struct{}{}:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}})
	start(t, host)
	expired, active := joinMessagePhone(t, host, "Expired guest"), joinMessagePhone(t, host, "Active guest")
	rootData, expiredData, activeData := []byte("root-owned bytes"), []byte("expired-phone-owned bytes"), []byte("active-phone-owned bytes")
	if _, err := host.StageAttachment(ctx, "root.bin", rootData); err != nil {
		t.Fatal(err)
	}
	ref, err := host.PhoneStageAttachment(ctx, expired.Credential, expired.CSRFToken, "expired.bin", expiredData)
	if err != nil {
		t.Fatal(err)
	}
	sent, err := host.PhoneSendAttachments(ctx, expired.Credential, expired.CSRFToken, peer.NostrPublicKey().Hex(), "", []Attachment{ref})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := host.PhoneStageAttachment(ctx, active.Credential, active.CSRFToken, "active.bin", activeData); err != nil {
		t.Fatal(err)
	}
	a, scope, release, err := host.acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	digest, _ := phoneDigest(expired.Credential)
	var encrypted string
	if err := a.db.QueryRowContext(scope, "SELECT record FROM phone_sessions WHERE digest=?", digest).Scan(&encrypted); err != nil {
		release()
		t.Fatal(err)
	}
	var session phoneSessionRecord
	if err := host.decryptPhone(scope, encrypted, &session); err != nil {
		release()
		t.Fatal(err)
	}
	session.CreatedAt = time.Now().Add(-PhoneSessionLifetime - time.Second).Unix()
	session.ExpiresAt = session.CreatedAt + int64(PhoneSessionLifetime/time.Second)
	encrypted, err = host.encryptPhone(scope, session)
	if err == nil {
		_, err = a.db.ExecContext(scope, "UPDATE phone_sessions SET expires=?,record=? WHERE digest=?", session.ExpiresAt, encrypted, digest)
	}
	release()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := host.PhoneAttachmentStorage(ctx, expired.Credential); !errors.Is(err, ErrPhoneSession) {
		t.Fatal("expired session accessed files", err)
	}
	status, err := host.AttachmentStorage(ctx)
	if err != nil || len(status.Hosted) != 2 || status.PoolFiles != 3 {
		t.Fatal("operator storage facts", err)
	}
	for _, phone := range status.Hosted {
		if phone.PublicKey == expired.Guest.PublicKey && (phone.Files != 1 || phone.Bytes != int64(len(expiredData)) || phone.ActiveSessions != 0) {
			t.Fatal("expired quota/session facts", phone)
		}
	}
	private, err := host.PhoneAttachmentStorage(ctx, active.Credential)
	if err != nil || len(private.Hosted) != 0 || private.Files != 1 {
		t.Fatal("phone saw other owners", err)
	}
	if err := host.ClearHostedAttachments(ctx, root.NostrPublicKey().Hex()); !errors.Is(err, ErrPhoneSession) {
		t.Fatal("phone selector accepted root", err)
	}
	if err := host.ClearHostedAttachments(ctx, peer.NostrPublicKey().Hex()); !errors.Is(err, ErrAttachmentMissing) {
		t.Fatal("unknown phone selector", err)
	}
	if err := host.ClearHostedAttachments(ctx, expired.Guest.PublicKey); err != nil {
		t.Fatal("expired guest cleanup needs no cookie", err)
	}
	status, err = host.AttachmentStorage(ctx)
	if err != nil || status.Files != 1 || status.Bytes != int64(len(rootData)) || status.PoolFiles != 2 || status.PoolBytes != int64(len(rootData)+len(activeData)) {
		t.Fatal("cleanup changed another namespace", err)
	}
	a, scope, release, err = host.acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	key, err := host.heldPhone(scope, a.db, expired.Guest.PublicKey)
	if err != nil {
		release()
		t.Fatal("cleanup deleted held identity", err)
	}
	codec := host.phoneCodec(a, key)
	entry, err := codec.phoneEntry(scope, a.db, expired.Guest.PublicKey, sent.ID)
	release()
	if err != nil || !equalAttachments(entry.message.Attachments, []Attachment{ref}) {
		t.Fatal("cleanup changed sealed message references", err)
	}
	if err := codec.ClearHostedAttachments(ctx, active.Guest.PublicKey); !errors.Is(err, ErrPhoneSession) {
		t.Fatal("phone codec gained operator cleanup", err)
	}
	snapshot, err := host.OfflineSnapshot(ctx)
	if err != nil || snapshot.MissingAttachments != 1 {
		t.Fatal("cleared send lost availability evidence", err)
	}
	// Real authenticated incoming files admit joined root/phone receive jobs.
	sender := NewService(Options{Identity: peer, DatabasePath: filepath.Join(t.TempDir(), "sender.db")})
	start(t, sender)
	remote, err := sender.StageAttachment(ctx, "remote.bin", bytes.Repeat([]byte("remote bytes"), 3000))
	if err != nil {
		t.Fatal(err)
	}
	toRoot, err := sender.SendAttachments(ctx, root.NostrPublicKey().Hex(), "", []Attachment{remote})
	if err != nil {
		t.Fatal(err)
	}
	toPhone, err := sender.SendAttachments(ctx, active.Guest.PublicKey, "", []Attachment{remote})
	if err != nil {
		t.Fatal(err)
	}
	packets, err := sender.OfflineEvents(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := host.ImportOffline(ctx, offlineTestID(41), packets); err != nil {
		t.Fatal(err)
	}
	job, err := host.StartAttachmentFetch(ctx, toRoot.ID, remote.ID)
	if err != nil {
		t.Fatal(err)
	}
	awaitRequest := func() {
		t.Helper()
		select {
		case <-entered:
		case <-time.After(time.Second):
			t.Fatal("receive did not own a request")
		}
	}
	awaitRequest()
	if err := host.ClearHostedAttachments(ctx, active.Guest.PublicKey); !errors.Is(err, ErrBusy) {
		t.Fatal("cleanup cancelled another owner's receive", err)
	}
	if _, err := host.CancelAttachmentFetch(ctx, job.ID); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool {
		status, err := host.AttachmentStorage(ctx)
		return err == nil && status.Job != nil && status.Job.State == "cancelled"
	})
	if _, err := host.PhoneStartAttachmentFetch(ctx, active.Credential, active.CSRFToken, toPhone.ID, remote.ID); err != nil {
		t.Fatal(err)
	}
	awaitRequest()
	if err := host.ClearHostedAttachments(ctx, active.Guest.PublicKey); err != nil {
		t.Fatal("cleanup failed to cancel selected phone's receive", err)
	}
	private, err = host.PhoneAttachmentStorage(ctx, active.Credential)
	if err != nil || private.Files != 0 || private.Bytes != 0 || private.Job != nil {
		t.Fatal("selected job/files retained", err)
	}
	if _, err := host.PhoneSession(ctx, active.Credential); err != nil {
		t.Fatal("file cleanup revoked a session", err)
	}
	if _, err := host.PhoneStageAttachment(ctx, active.Credential, active.CSRFToken, "again.bin", activeData); err != nil {
		t.Fatal(err)
	}
	if err := host.RevokePhoneGuestSessions(ctx, active.Guest.PublicKey); err != nil {
		t.Fatal(err)
	}
	if err := host.ClearHostedAttachments(ctx, active.Guest.PublicKey); err != nil {
		t.Fatal("revoked guest stranded quota", err)
	}
	status, err = host.AttachmentStorage(ctx)
	if err != nil || status.PoolFiles != 1 || status.PoolBytes != int64(len(rootData)) {
		t.Fatal("host quota not recovered", err)
	}
}
