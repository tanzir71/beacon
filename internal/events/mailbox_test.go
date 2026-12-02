package events

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip59"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestMailboxStoresOnlyCiphertext(t *testing.T) {
	senderID, mailboxID, recipientID := newIdentity(t), newIdentity(t), newIdentity(t)
	sender := NewService(Options{Identity: senderID, DatabasePath: filepath.Join(t.TempDir(), "sender.db")})
	recipient := NewService(Options{Identity: recipientID, DatabasePath: filepath.Join(t.TempDir(), "recipient.db")})
	path := filepath.Join(t.TempDir(), "mailbox.db")
	mailbox := NewService(Options{Identity: mailboxID, DatabasePath: path})
	start(t, sender)
	start(t, recipient)
	stop := start(t, mailbox)
	const secret = "private mailbox body 583be59c that the forwarding computer must never learn"
	message, err := sender.Send(t.Context(), recipientID.NostrPublicKey().Hex(), secret)
	if err != nil {
		t.Fatal(err)
	}
	packets, err := sender.WrappedEvents(t.Context())
	if err != nil || len(packets) != 1 {
		t.Fatal("outgoing ciphertext missing", err)
	}
	packet := packets[0]
	var event nostr.Event
	if err := json.Unmarshal(packet, &event); err != nil {
		t.Fatal(err)
	}
	acceptance, err := mailbox.StoreMailbox(t.Context(), packet)
	if err != nil || !VerifyMailboxAcceptance(acceptance, mailboxID.NostrPublicKey().Hex(), recipientID.NostrPublicKey().Hex(), event.ID.Hex(), time.Now()) {
		t.Fatal("durable named acceptance missing", acceptance, err)
	}
	if acceptance.ExpiresAt-acceptance.StoredAt != policy.MailboxRetentionSeconds {
		t.Fatal("wrong retention", acceptance)
	}
	if VerifyMailboxAcceptance(acceptance, senderID.NostrPublicKey().Hex(), recipientID.NostrPublicKey().Hex(), event.ID.Hex(), time.Now()) || VerifyMailboxAcceptance(acceptance, mailboxID.NostrPublicKey().Hex(), senderID.NostrPublicKey().Hex(), event.ID.Hex(), time.Now()) {
		t.Fatal("acceptance borrowed a different mailbox/recipient")
	}
	duplicate, err := mailbox.StoreMailbox(t.Context(), packet)
	if err != nil || !bytes.Equal(duplicate.Proof, acceptance.Proof) || duplicate.ExpiresAt != acceptance.ExpiresAt {
		t.Fatal("duplicate changed original commitment", duplicate, err)
	}
	wrong, err := mailbox.MailboxPage(t.Context(), senderID.NostrPublicKey().Hex(), "")
	if err != nil || len(wrong.Events) != 0 {
		t.Fatal("foreign recipient obtained ciphertext", err)
	}
	a, ctx, release, err := mailbox.acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var encrypted string
	err = a.db.QueryRowContext(ctx, "SELECT record FROM mailbox_events WHERE id=?", event.ID.Hex()).Scan(&encrypted)
	release()
	if err != nil || bytes.Contains([]byte(encrypted), []byte(secret)) || bytes.Contains([]byte(encrypted), packet) {
		t.Fatal("mailbox persisted unprotected content", err)
	}
	if messages, err := mailbox.Messages(t.Context(), senderID.NostrPublicKey().Hex()); err != nil || len(messages) != 0 {
		t.Fatal("mailbox decrypted private messages", messages, err)
	}
	if messages, err := sender.Messages(t.Context(), recipientID.NostrPublicKey().Hex()); err != nil || len(messages) != 1 || messages[0].Status != "queued" {
		t.Fatal("storage acceptance became recipient delivery", messages, err)
	}
	stop()
	data, err := readStoreFile(path)
	if err != nil || bytes.Contains(data, []byte(secret)) {
		t.Fatal("private body in mailbox file", err)
	}
	mailbox = NewService(Options{Identity: mailboxID, DatabasePath: path})
	stop = start(t, mailbox)
	page, err := mailbox.MailboxPage(t.Context(), recipientID.NostrPublicKey().Hex(), "")
	if err != nil || len(page.Events) != 1 || !bytes.Equal(page.Events[0].Payload, packet) || !bytes.Equal(page.Events[0].Acceptance.Proof, acceptance.Proof) {
		t.Fatal("restart lost authenticated retention", page, err)
	}
	if err := mailbox.DeleteMailbox(t.Context(), senderID.NostrPublicKey().Hex(), event.ID.Hex()); err != nil {
		t.Fatal(err)
	}
	page, err = mailbox.MailboxPage(t.Context(), recipientID.NostrPublicKey().Hex(), "")
	if err != nil || len(page.Events) != 1 {
		t.Fatal("foreign deletion retired recipient data", page, err)
	}
	receipt, err := recipient.ReceiveVia(t.Context(), PathBeaconMailbox, page.Events[0].Payload)
	if err != nil || len(receipt) == 0 {
		t.Fatal("recipient did not consume ciphertext", err)
	}
	if _, err := sender.ReceiveVia(t.Context(), PathBeaconMailbox, receipt); err != nil {
		t.Fatal(err)
	}
	got, err := sender.Messages(t.Context(), recipientID.NostrPublicKey().Hex())
	if err != nil || len(got) != 1 || got[0].Status != "delivered" || got[0].ID != message.ID {
		t.Fatal("actual recipient receipt did not deliver", got, err)
	}
	if err := mailbox.DeleteMailbox(t.Context(), recipientID.NostrPublicKey().Hex(), event.ID.Hex()); err != nil {
		t.Fatal(err)
	}
	page, err = mailbox.MailboxPage(t.Context(), recipientID.NostrPublicKey().Hex(), "")
	if err != nil || len(page.Events) != 0 {
		t.Fatal("recipient retirement failed", page, err)
	}
	stop()
	wrongOwner := NewService(Options{Identity: newIdentity(t), DatabasePath: path})
	if err := wrongOwner.Run(t.Context()); !errors.Is(err, ErrStore) {
		t.Fatal("wrong owner opened mailbox store", err)
	}
}

func TestMailboxExpiryAndInvalidPacketSmoke(t *testing.T) {
	owner, recipient := newIdentity(t), newIdentity(t)
	service := NewService(Options{Identity: owner, DatabasePath: filepath.Join(t.TempDir(), "mailbox.db")})
	start(t, service)
	create := func(expiration string) []byte {
		t.Helper()
		rumor := nostr.Event{Kind: nostr.KindDirectMessage, Content: "opaque retention check", Tags: nostr.Tags{{"p", recipient.NostrPublicKey().Hex()}}, CreatedAt: nostr.Now()}
		if err := owner.Signer().SignEvent(t.Context(), &rumor); err != nil {
			t.Fatal(err)
		}
		event, err := nip59.GiftWrap(rumor, recipient.NostrPublicKey(), func(plain string) (string, error) {
			return owner.Signer().Encrypt(t.Context(), plain, recipient.NostrPublicKey())
		}, func(event *nostr.Event) error { return owner.Signer().SignEvent(t.Context(), event) }, func(event *nostr.Event) { event.Tags = append(event.Tags, nostr.Tag{"expiration", expiration}) })
		if err != nil {
			t.Fatal(err)
		}
		wire, err := json.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}
		return wire
	}
	if _, err := service.StoreMailbox(t.Context(), create("1")); !errors.Is(err, ErrMailboxPacket) {
		t.Fatal("expired event accepted", err)
	}
	if _, err := service.StoreMailbox(t.Context(), bytes.Repeat([]byte{'x'}, MaxPayloadBytes+1)); !errors.Is(err, ErrMailboxPacket) {
		t.Fatal("oversized event accepted", err)
	}
	packet := create("not-a-timestamp")
	if _, err := service.StoreMailbox(t.Context(), packet); !errors.Is(err, ErrMailboxPacket) {
		t.Fatal("invalid expiration accepted", err)
	}
	var plaintext nostr.Event
	if err := json.Unmarshal(packet, &plaintext); err != nil {
		t.Fatal(err)
	}
	plaintext.Content = "a signed event must not trick the mailbox into storing this plaintext"
	plaintext.Tags = nostr.Tags{{"p", recipient.NostrPublicKey().Hex()}}
	if err := owner.Signer().SignEvent(t.Context(), &plaintext); err != nil {
		t.Fatal(err)
	}
	plainPacket, err := json.Marshal(plaintext)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.StoreMailbox(t.Context(), plainPacket); !errors.Is(err, ErrMailboxPacket) {
		t.Fatal("signed plaintext accepted as encrypted payload", err)
	}
	deadline := time.Now().Unix() + 2
	packet = create(strconv.FormatInt(deadline, 10))
	accepted, err := service.StoreMailbox(t.Context(), packet)
	if err != nil || accepted.ExpiresAt != deadline || !VerifyMailboxAcceptance(accepted, owner.NostrPublicKey().Hex(), recipient.NostrPublicKey().Hex(), accepted.Event, time.Now()) {
		t.Fatal("earlier NIP-40 expiry lost", accepted, err)
	}
	time.Sleep(time.Until(time.Unix(deadline, 0)) + time.Millisecond)
	page, err := service.MailboxPage(t.Context(), recipient.NostrPublicKey().Hex(), "")
	if err != nil || len(page.Events) != 0 || VerifyMailboxAcceptance(accepted, owner.NostrPublicKey().Hex(), recipient.NostrPublicKey().Hex(), accepted.Event, time.Now()) {
		t.Fatal("expired envelope still offered", page, err)
	}
	if _, err := service.StoreMailbox(t.Context(), packet); !errors.Is(err, ErrMailboxPacket) {
		t.Fatal("reoffering expired envelope extended retention", err)
	}
}
