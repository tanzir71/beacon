package events

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/policy"
)

const mailboxDomain = "beacon/mailbox/retained/v1"
const mailboxRecordMarker = "beacon/mailbox/nip44-self/v1:"
const maxMailboxCipherBytes = 2 * MaxPayloadBytes

var (
	ErrMailboxPacket = i18n.Errorf("mailbox.errorPacket")
	ErrMailboxFull   = i18n.Errorf("mailbox.errorFull")
)

// mailboxPacket checks only the public signed envelope and ciphertext framing.
// Only its recipient can authenticate/decrypt the seal and private message.
func (s *Service) mailboxPacket(payload []byte, now time.Time, signature func(nostr.Event) bool) (nostr.Event, string, int64, error) {
	var event nostr.Event
	if len(payload) == 0 || len(payload) > MaxPayloadBytes || json.Unmarshal(payload, &event) != nil || !s.validOuterWith(event, false, signature) || event.CreatedAt <= 0 || int64(event.CreatedAt) > now.Unix()+300 {
		return event, "", 0, ErrMailboxPacket
	}
	if len(event.Content) < 132 || len(event.Content) > MaxPayloadBytes {
		return event, "", 0, ErrMailboxPacket
	}
	cipher, err := base64.StdEncoding.Strict().DecodeString(event.Content)
	if err != nil || len(cipher) < 99 || cipher[0] != 2 {
		return event, "", 0, ErrMailboxPacket
	}
	recipient := ""
	expires := now.Unix() + policy.MailboxRetentionSeconds
	expirationSeen := false
	for _, tag := range event.Tags {
		if len(tag) == 0 {
			return event, "", 0, ErrMailboxPacket
		}
		switch tag[0] {
		case "p":
			if recipient != "" || len(tag) != 2 || !canonicalEventID(tag[1]) {
				return event, "", 0, ErrMailboxPacket
			}
			if _, err := nostr.PubKeyFromHex(tag[1]); err != nil {
				return event, "", 0, ErrMailboxPacket
			}
			recipient = tag[1]
		case "expiration":
			if expirationSeen || len(tag) != 2 {
				return event, "", 0, ErrMailboxPacket
			}
			expirationSeen = true
			deadline, err := strconv.ParseInt(tag[1], 10, 64)
			if err != nil || strconv.FormatInt(deadline, 10) != tag[1] || deadline <= now.Unix() {
				return event, "", 0, ErrMailboxPacket
			}
			expires = min(expires, deadline)
		}
	}
	if recipient == "" {
		return event, "", 0, ErrMailboxPacket
	}
	return event, recipient, expires, nil
}

func mailboxReceiptEvent(acceptance policy.MailboxAcceptance) nostr.Event {
	return nostr.Event{Kind: nostr.KindApplicationSpecificData, CreatedAt: nostr.Timestamp(acceptance.StoredAt), Content: "", Tags: nostr.Tags{
		{"d", mailboxDomain + "/" + acceptance.Event}, {"e", acceptance.Event}, {"p", acceptance.Recipient}, {"expiration", strconv.FormatInt(acceptance.ExpiresAt, 10)},
	}}
}

// VerifyMailboxAcceptance authenticates a particular mailbox's commit fact.
// The transport must independently establish that mailbox's current authority.
func VerifyMailboxAcceptance(value policy.MailboxAcceptance, mailbox, recipient, event string, now time.Time) bool {
	return validMailboxAcceptance(value, mailbox, recipient, event, now, true, startupSignature)
}

func validMailboxAcceptance(value policy.MailboxAcceptance, mailbox, recipient, event string, now time.Time, live bool, signature func(nostr.Event) bool) bool {
	if !canonicalEventID(mailbox) || !canonicalEventID(recipient) || !canonicalEventID(event) || value.Mailbox != mailbox || value.Recipient != recipient || value.Event != event || value.StoredAt <= 0 || value.StoredAt > now.Unix()+300 || value.ExpiresAt <= value.StoredAt || value.ExpiresAt-value.StoredAt > policy.MailboxRetentionSeconds || live && value.ExpiresAt <= now.Unix() || len(value.Proof) == 0 || len(value.Proof) > 2048 {
		return false
	}
	var proof nostr.Event
	if json.Unmarshal(value.Proof, &proof) != nil || proof.PubKey.Hex() != mailbox || proof.ID != proof.GetID() || !signature(proof) {
		return false
	}
	expected := mailboxReceiptEvent(value)
	return proof.Kind == expected.Kind && proof.CreatedAt == expected.CreatedAt && proof.Content == expected.Content && sameMailboxTags(proof.Tags, expected.Tags)
}

func sameMailboxTags(a, b nostr.Tags) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if len(a[i]) != len(b[i]) {
			return false
		}
		for j := range a[i] {
			if a[i][j] != b[i][j] {
				return false
			}
		}
	}
	return true
}

func (s *Service) signMailboxAcceptance(ctx context.Context, event, recipient string, now time.Time, expires int64) (policy.MailboxAcceptance, error) {
	value := policy.MailboxAcceptance{Mailbox: s.options.Identity.NostrPublicKey().Hex(), Event: event, Recipient: recipient, StoredAt: now.Unix(), ExpiresAt: expires}
	proof := mailboxReceiptEvent(value)
	if err := s.options.Identity.Signer().SignEvent(ctx, &proof); err != nil {
		return value, err
	}
	encoded, err := json.Marshal(proof)
	value.Proof = encoded
	return value, err
}

func (s *Service) encodeMailbox(ctx context.Context, value policy.MailboxEnvelope) (string, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return s.options.Identity.Signer().Encrypt(ctx, mailboxRecordMarker+string(data), s.options.Identity.NostrPublicKey())
}

func (s *Service) decodeMailbox(ctx context.Context, id, recipient string, size int, expires int64, record string, now time.Time, signature func(nostr.Event) bool) (policy.MailboxEnvelope, error) {
	var value policy.MailboxEnvelope
	if len(record) == 0 || len(record) > maxMailboxCipherBytes || size <= 0 || size > MaxPayloadBytes {
		return value, ErrStore
	}
	plain, err := s.options.Identity.Signer().Decrypt(ctx, record, s.options.Identity.NostrPublicKey())
	if err != nil || !strings.HasPrefix(plain, mailboxRecordMarker) || json.Unmarshal([]byte(strings.TrimPrefix(plain, mailboxRecordMarker)), &value) != nil || len(value.Payload) != size {
		return value, ErrStore
	}
	// Validate at the original acceptance instant, so an expired but authentic
	// row can be verified before startup removes it. Its deadline never changes.
	accepted := time.Unix(value.Acceptance.StoredAt, 0)
	event, to, deadline, err := s.mailboxPacket(value.Payload, accepted, signature)
	if err != nil || event.ID.Hex() != id || to != recipient || deadline != expires || value.Acceptance.ExpiresAt != expires || !validMailboxAcceptance(value.Acceptance, s.options.Identity.NostrPublicKey().Hex(), recipient, id, now, false, signature) {
		return value, ErrStore
	}
	return value, nil
}

// StoreMailbox returns a named SDK-signed acceptance only after a FULL-sync
// SQLite commit. It neither decrypts the recipient's message nor delivers it.
// Network entry points must supply their captured session/policy-bound context.
func (s *Service) StoreMailbox(ctx context.Context, payload []byte) (policy.MailboxAcceptance, error) {
	now := time.Now()
	event, recipient, expires, err := s.mailboxPacket(payload, now, s.verifySignature)
	if err != nil {
		return policy.MailboxAcceptance{}, err
	}
	canonical, err := json.Marshal(event)
	if err != nil || len(canonical) > MaxPayloadBytes {
		return policy.MailboxAcceptance{}, ErrMailboxPacket
	}
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return policy.MailboxAcceptance{}, err
	}
	defer release()
	a.evidence.Lock()
	defer a.evidence.Unlock()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return policy.MailboxAcceptance{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "DELETE FROM mailbox_events WHERE expires<=?", now.Unix()); err != nil {
		return policy.MailboxAcceptance{}, err
	}
	var rowRecipient, record string
	var size int
	var rowExpires int64
	err = tx.QueryRowContext(ctx, "SELECT recipient,size,expires,record FROM mailbox_events WHERE id=?", event.ID.Hex()).Scan(&rowRecipient, &size, &rowExpires, &record)
	if err == nil {
		value, err := s.decodeMailbox(ctx, event.ID.Hex(), rowRecipient, size, rowExpires, record, now, s.verifySignature)
		if err != nil || rowRecipient != recipient || !bytes.Equal(value.Payload, canonical) {
			return policy.MailboxAcceptance{}, ErrStore
		}
		if value.Acceptance.ExpiresAt <= time.Now().Unix() {
			return policy.MailboxAcceptance{}, ErrMailboxPacket
		}
		if err := tx.Commit(); err != nil {
			return policy.MailboxAcceptance{}, err
		}
		return value.Acceptance, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return policy.MailboxAcceptance{}, err
	}
	var count, total, recipientBytes int
	if err := tx.QueryRowContext(ctx, "SELECT count(*),COALESCE(sum(size),0),COALESCE(sum(CASE WHEN recipient=? THEN size ELSE 0 END),0) FROM mailbox_events", recipient).Scan(&count, &total, &recipientBytes); err != nil {
		return policy.MailboxAcceptance{}, err
	}
	if count >= policy.MailboxEvents || total > policy.MailboxTotalBytes-len(canonical) || recipientBytes > policy.MailboxRecipientBytes-len(canonical) {
		return policy.MailboxAcceptance{}, ErrMailboxFull
	}
	acceptance, err := s.signMailboxAcceptance(ctx, event.ID.Hex(), recipient, now, expires)
	if err != nil {
		return policy.MailboxAcceptance{}, err
	}
	record, err = s.encodeMailbox(ctx, policy.MailboxEnvelope{Acceptance: acceptance, Payload: canonical})
	if err != nil {
		return policy.MailboxAcceptance{}, err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO mailbox_events(id,recipient,size,expires,record) VALUES(?,?,?,?,?)", event.ID.Hex(), recipient, len(canonical), expires, record); err != nil {
		return policy.MailboxAcceptance{}, err
	}
	if expires <= time.Now().Unix() {
		return policy.MailboxAcceptance{}, ErrMailboxPacket
	}
	if err := tx.Commit(); err != nil {
		return policy.MailboxAcceptance{}, err
	}
	return acceptance, nil
}

// MailboxPage returns only one authenticated recipient's still-live ciphertext.
// The transport supplies its secured remote key, never a caller-selected key.
func (s *Service) MailboxPage(ctx context.Context, recipient, after string) (policy.MailboxPage, error) {
	return s.mailboxPageFor(ctx, []string{recipient}, after)
}

func (s *Service) mailboxPageFor(ctx context.Context, recipients []string, after string) (policy.MailboxPage, error) {
	page := policy.MailboxPage{Events: []policy.MailboxEnvelope{}, Next: after}
	if len(recipients) == 0 || len(recipients) > MaxPhoneGuests+1 || after != "" && !canonicalEventID(after) {
		return page, ErrMailboxPacket
	}
	args := make([]any, 0, len(recipients)+3)
	for _, recipient := range recipients {
		if !canonicalEventID(recipient) {
			return page, ErrMailboxPacket
		}
		args = append(args, recipient)
	}
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return page, err
	}
	defer release()
	now := time.Now()
	args = append(args, after, now.Unix(), policy.MailboxPageEvents+1)
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(recipients)), ",")
	rows, err := a.db.QueryContext(ctx, "SELECT id,recipient,size,expires,record FROM mailbox_events WHERE recipient IN ("+placeholders+") AND id>? AND expires>? ORDER BY id LIMIT ?", args...)
	if err != nil {
		return page, err
	}
	defer func() { _ = rows.Close() }()
	scanned := 0
	for rows.Next() {
		var id, recipient, record string
		var size int
		var expires int64
		if err := rows.Scan(&id, &recipient, &size, &expires, &record); err != nil {
			return page, err
		}
		scanned++
		value, err := s.decodeMailbox(ctx, id, recipient, size, expires, record, now, s.verifySignature)
		if err != nil {
			return page, err
		}
		if expires <= time.Now().Unix() {
			page.Next = id
			continue
		}
		candidate := append(page.Events, value)
		encoded, err := json.Marshal(policy.MailboxPage{Events: candidate, Next: id, More: true})
		if err != nil {
			return page, err
		}
		if len(page.Events) >= policy.MailboxPageEvents || len(encoded) > policy.MailboxPageBytes {
			page.More = true
			break
		}
		page.Events = candidate
		page.Next = id
	}
	if scanned == policy.MailboxPageEvents+1 {
		page.More = true
	}
	return page, rows.Err()
}

// DeleteMailbox is scoped to the authenticated recipient and exact envelope ID.
// A fetch alone never retires data; recipients call this after durable consume.
func (s *Service) DeleteMailbox(ctx context.Context, recipient, id string) error {
	if !canonicalEventID(recipient) || !canonicalEventID(id) {
		return ErrMailboxPacket
	}
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	_, err = a.db.ExecContext(ctx, "DELETE FROM mailbox_events WHERE recipient=? AND id=?", recipient, id)
	return err
}

func (s *Service) validateMailbox(ctx context.Context, tx *sql.Tx, signature func(nostr.Event) bool) error {
	rows, err := tx.QueryContext(ctx, "SELECT id,recipient,size,expires,record FROM mailbox_events LIMIT ?", policy.MailboxEvents+1)
	if err != nil {
		return err
	}
	now := time.Now()
	count, total := 0, 0
	perRecipient := map[string]int{}
	for rows.Next() {
		var id, recipient, record string
		var size int
		var expires int64
		if err := rows.Scan(&id, &recipient, &size, &expires, &record); err != nil {
			_ = rows.Close()
			return err
		}
		if _, err := s.decodeMailbox(ctx, id, recipient, size, expires, record, now, signature); err != nil {
			_ = rows.Close()
			return err
		}
		count++
		total += size
		perRecipient[recipient] += size
		if count > policy.MailboxEvents || total > policy.MailboxTotalBytes || perRecipient[recipient] > policy.MailboxRecipientBytes {
			_ = rows.Close()
			return ErrStore
		}
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM mailbox_events WHERE expires<=?", now.Unix())
	return err
}
