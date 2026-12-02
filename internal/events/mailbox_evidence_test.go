package events

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestNamedMailboxSenderEvidenceSmoke(t *testing.T) {
	senderID, mailboxID, recipientID := newIdentity(t), newIdentity(t), newIdentity(t)
	mailbox := NewService(Options{Identity: mailboxID, DatabasePath: filepath.Join(t.TempDir(), "mailbox.db")})
	start(t, mailbox)
	var stores, direct atomic.Int32
	options := Options{Identity: senderID, DatabasePath: filepath.Join(t.TempDir(), "sender.db"), Paths: func(context.Context, string) ([]DeliveryPath, error) {
		return []DeliveryPath{
			{Kind: PathBeaconMailbox, Deliver: func(ctx context.Context, _ string, packet []byte) (DeliveryResult, error) {
				stores.Add(1)
				value, err := mailbox.StoreMailbox(ctx, packet)
				return DeliveryResult{Retained: &value}, err
			}},
			{Kind: PathInternet, Deliver: func(context.Context, string, []byte) (DeliveryResult, error) {
				direct.Add(1)
				return DeliveryResult{Accepted: true}, nil
			}},
		}, nil
	}}
	sender := NewService(options)
	stop := start(t, sender)
	m, err := sender.Send(t.Context(), recipientID.NostrPublicKey().Hex(), "keep retrying while a named mailbox holds this copy")
	if err != nil {
		t.Fatal(err)
	}
	read := func() Message {
		t.Helper()
		values, err := sender.Messages(t.Context(), recipientID.NostrPublicKey().Hex())
		if err != nil || len(values) != 1 {
			t.Fatal(values, err)
		}
		return values[0]
	}
	eventually(t, func() bool { return read().Status == "in_mailbox" })
	view := read()
	if view.Mailbox != mailboxID.NostrPublicKey().Hex() || view.MailboxExpiresAt <= time.Now().Unix() || view.FirstPath != "" || view.ConfirmedAt != 0 {
		t.Fatal("storage became device delivery or lost its name", view)
	}
	a, ctx, release, err := sender.acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var encrypted, status string
	err = a.db.QueryRowContext(ctx, "SELECT record,status FROM messages WHERE id=?", m.ID).Scan(&encrypted, &status)
	canonical, decryptErr := sender.decrypt(ctx, m.ID, encrypted)
	if err != nil || decryptErr != nil || status != "queued" || canonical.Status != "queued" || len(canonical.Mailboxes) != 1 {
		release()
		t.Fatal("mailbox holding removed retry ownership", status, canonical, err, decryptErr)
	}
	_, err = a.db.ExecContext(ctx, "UPDATE messages SET next=0 WHERE id=?", m.ID)
	release()
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { return direct.Load() >= 2 })
	if stores.Load() != 1 {
		t.Fatal("live retention was unnecessarily reoffered", stores.Load())
	}
	if expired := sender.mailboxPresentation(canonical, time.Unix(view.MailboxExpiresAt, 0)); expired.Status != "queued" || expired.Mailbox != "" {
		t.Fatal("expired commitment remained displayed", expired)
	}
	stop()
	sender = NewService(options)
	start(t, sender)
	if got := read(); got.Status != "in_mailbox" || got.Mailbox != view.Mailbox || got.MailboxExpiresAt != view.MailboxExpiresAt {
		t.Fatal("restart lost stored commitment", got)
	}
	recipient := NewService(Options{Identity: recipientID, DatabasePath: filepath.Join(t.TempDir(), "recipient.db")})
	start(t, recipient)
	page, err := mailbox.MailboxPage(t.Context(), recipientID.NostrPublicKey().Hex(), "")
	if err != nil || len(page.Events) != 1 {
		t.Fatal(page, err)
	}
	receipt, err := recipient.ReceiveVia(t.Context(), PathBeaconMailbox, page.Events[0].Payload)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sender.ReceiveVia(t.Context(), PathBeaconMailbox, receipt); err != nil {
		t.Fatal(err)
	}
	if got := read(); got.Status != "delivered" || got.FirstPath != PathBeaconMailbox || got.Mailbox != "" {
		t.Fatal("recipient proof did not supersede storage", got)
	}
	a, ctx, release, err = sender.acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	err = sender.savePathEvidence(ctx, a, canonical, 0, time.Now().Add(time.Second))
	release()
	if err != nil {
		t.Fatal(err)
	}
	if got := read(); got.Status != "delivered" || len(got.Receipts) != 1 {
		t.Fatal("late storage result downgraded recipient proof", got)
	}
}

func TestUnqualifiedMailboxAcceptanceStaysQueuedSmoke(t *testing.T) {
	senderID, mailboxID, recipientID := newIdentity(t), newIdentity(t), newIdentity(t)
	mailbox := NewService(Options{Identity: mailboxID, DatabasePath: filepath.Join(t.TempDir(), "mailbox.db")})
	start(t, mailbox)
	sender := NewService(Options{Identity: senderID, DatabasePath: filepath.Join(t.TempDir(), "sender.db"), Paths: func(context.Context, string) ([]DeliveryPath, error) {
		return []DeliveryPath{{Kind: PathBeaconMailbox, Deliver: func(ctx context.Context, _ string, packet []byte) (DeliveryResult, error) {
			value, err := mailbox.StoreMailbox(ctx, packet)
			value.Recipient = senderID.NostrPublicKey().Hex()
			return DeliveryResult{Accepted: true, Retained: &value}, err
		}}}, nil
	}})
	start(t, sender)
	if _, err := sender.Send(t.Context(), recipientID.NostrPublicKey().Hex(), "a signed commitment must match its actual recipient"); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool {
		values, err := sender.Messages(t.Context(), recipientID.NostrPublicKey().Hex())
		if err != nil {
			t.Fatal(err)
		}
		if len(values) != 1 || len(values[0].Paths) == 0 {
			return false
		}
		got := values[0]
		if got.Status != "queued" || len(got.Mailboxes) != 0 || got.Mailbox != "" {
			t.Fatal("unqualified acceptance became mailbox delivery", got)
		}
		return got.Paths[0].Outcomes.Failed > 0
	})
}
