package events

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/identity"
)

const sharedMessageCounts = `SELECT
 (SELECT count(*) FROM messages)+(SELECT count(*) FROM phone_messages),
 (SELECT count(*) FROM messages WHERE outgoing=1 AND status='queued')+(SELECT count(*) FROM phone_messages WHERE outgoing=1 AND status='queued')`
const phoneColumns = `id,peer,created,status,outgoing,record,wrapped,next,attempts,receipt,receipt_pending,receipt_next,completion,completion_pending,completion_next`

type phoneEntry struct {
	id, peer, status, record, receipt, completion         string
	created, next, receiptNext, completionNext            int64
	outgoing, attempts, receiptPending, completionPending int
	payload                                               []byte
	message                                               Message
	receipts, completions                                 receiptOutbox
}

func (entry phoneEntry) releasedCapacity() bool {
	receipts, _ := entry.receipts.index()
	completions, _ := entry.completions.index()
	return receipts < entry.receiptPending || completions < entry.completionPending || entry.status == "queued" && entry.message.Status != "queued"
}

type phoneScanner interface{ Scan(...any) error }
type phoneQuery interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (entry *phoneEntry) scan(row phoneScanner) error {
	return row.Scan(&entry.id, &entry.peer, &entry.created, &entry.status, &entry.outgoing, &entry.record, &entry.payload, &entry.next, &entry.attempts, &entry.receipt, &entry.receiptPending, &entry.receiptNext, &entry.completion, &entry.completionPending, &entry.completionNext)
}

// A codec reuses the existing SDK/record/control implementation with a held
// phone key. It opens no store, worker, network host or independent signature
// cache. The actual invocation and SQL connection still belong to the host.
func (s *Service) phoneCodec(a *invocation, id *identity.Identity) *Service {
	return &Service{options: Options{Identity: id, Policy: s.options.Policy, Paths: func(ctx context.Context, to string) ([]DeliveryPath, error) {
		if s.options.PhonePaths == nil {
			return nil, nil
		}
		return s.options.PhonePaths(ctx, id.NostrPublicKey().Hex(), to)
	}}, host: s, hostScope: a, internet: s.internet}
}

func (s *Service) heldPhone(ctx context.Context, q phoneQuery, public string) (*identity.Identity, error) {
	if public == s.options.Identity.NostrPublicKey().Hex() {
		return s.options.Identity, nil
	}
	var encrypted string
	if err := q.QueryRowContext(ctx, "SELECT record FROM phone_guests WHERE public=?", public).Scan(&encrypted); err != nil {
		return nil, err
	}
	_, id, err := s.decodePhoneKey(ctx, public, encrypted)
	return id, err
}

func (s *Service) decodePhoneEntry(ctx context.Context, entry *phoneEntry) error {
	return s.decodePhoneEntryWith(ctx, entry, s.verifySignature)
}

func (s *Service) decodePhoneEntryWith(ctx context.Context, entry *phoneEntry, signature func(nostr.Event) bool) error {
	m, err := s.decrypt(ctx, entry.id, entry.record)
	owner := s.options.Identity.NostrPublicKey().Hex()
	if err != nil || entry.created != m.CreatedAt || entry.status != m.Status || entry.next < 0 || entry.attempts < 0 || entry.attempts > 16 || entry.outgoing != 0 && entry.outgoing != 1 || entry.outgoing == 1 && (m.From != owner || m.To != entry.peer) || entry.outgoing == 0 && (m.To != owner || m.From != entry.peer) {
		return ErrStore
	}
	to, err := nostr.PubKeyFromHex(m.To)
	if err != nil {
		return ErrStore
	}
	if _, err := s.storedWrap(to, entry.payload, signature); err != nil {
		return err
	}
	entry.message = m
	for _, completion := range []bool{false, true} {
		cipher, pending, next := entry.receipt, entry.receiptPending, entry.receiptNext
		if completion {
			cipher, pending, next = entry.completion, entry.completionPending, entry.completionNext
		}
		if cipher == "" {
			if pending != 0 || next != 0 {
				return ErrStore
			}
			continue
		}
		value, err := s.decryptControlOutboxWith(ctx, entry.id, cipher, pending, next, completion, signature)
		if err != nil || s.validateControlMessageBinding(value, completion, messageControlBinding(m, entry.outgoing)) != nil {
			return ErrStore
		}
		if completion {
			entry.completions = value
		} else {
			entry.receipts = value
		}
	}
	return nil
}

func (s *Service) phoneEntry(ctx context.Context, q phoneQuery, owner, id string) (phoneEntry, error) {
	var entry phoneEntry
	if err := entry.scan(q.QueryRowContext(ctx, "SELECT "+phoneColumns+" FROM phone_messages WHERE owner=? AND id=?", owner, id)); err != nil {
		return entry, err
	}
	err := s.decodePhoneEntry(ctx, &entry)
	return entry, err
}

func (s *Service) encodePhoneControl(ctx context.Context, value receiptOutbox) (string, int, int64, error) {
	if len(value.Returns) == 0 {
		return "", 0, 0, nil
	}
	plain, err := json.Marshal(value)
	if err != nil {
		return "", 0, 0, err
	}
	encrypted, err := s.options.Identity.Signer().Encrypt(ctx, string(plain), s.options.Identity.NostrPublicKey())
	if err != nil || len(encrypted) > maxRecordBytes {
		return "", 0, 0, ErrStore
	}
	pending, next := value.index()
	return encrypted, pending, next, nil
}

func (s *Service) savePhoneEntry(ctx context.Context, tx *sql.Tx, entry *phoneEntry, insert bool) error {
	record, err := s.encrypt(ctx, entry.message)
	if err != nil {
		return err
	}
	receipt, rp, rn, err := s.encodePhoneControl(ctx, entry.receipts)
	if err != nil {
		return err
	}
	completion, cp, cn, err := s.encodePhoneControl(ctx, entry.completions)
	if err != nil {
		return err
	}
	var receipts, completions int
	if err := tx.QueryRowContext(ctx, `SELECT
 (SELECT coalesce(sum(pending),0) FROM receipt_outbox)+(SELECT coalesce(sum(receipt_pending),0) FROM phone_messages),
 (SELECT coalesce(sum(pending),0) FROM receipt_completions)+(SELECT coalesce(sum(completion_pending),0) FROM phone_messages)`).Scan(&receipts, &completions); err != nil {
		return err
	}
	if receipts-entry.receiptPending+rp > MaxQueued || completions-entry.completionPending+cp > MaxQueued {
		return ErrBusy
	}
	owner := s.options.Identity.NostrPublicKey().Hex()
	if insert {
		var total, queued int
		if err := tx.QueryRowContext(ctx, sharedMessageCounts).Scan(&total, &queued); err != nil {
			return err
		}
		if total >= MaxMessages || entry.outgoing == 1 && entry.message.Status == "queued" && queued >= MaxQueued {
			return ErrBusy
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO phone_messages(owner,id,peer,created,status,outgoing,record,wrapped,next,attempts,receipt,receipt_pending,receipt_next,completion,completion_pending,completion_next) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, owner, entry.message.ID, entry.peer, entry.message.CreatedAt, entry.message.Status, entry.outgoing, record, entry.payload, entry.next, entry.attempts, receipt, rp, rn, completion, cp, cn)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE phone_messages SET status=?,record=?,next=?,attempts=?,receipt=?,receipt_pending=?,receipt_next=?,completion=?,completion_pending=?,completion_next=? WHERE owner=? AND id=?`, entry.message.Status, record, entry.next, entry.attempts, receipt, rp, rn, completion, cp, cn, owner, entry.message.ID)
	}
	return err
}

// PhoneSend resolves the cookie and its CSRF inside this actual owned write.
// The SDK rumor/seal are authored by that phone, never the desktop signer.
func (s *Service) PhoneSend(ctx context.Context, credential, csrf, to, body string) (Message, error) {
	return s.PhoneSendAttachments(ctx, credential, csrf, to, body, nil)
}

func (s *Service) PhoneSendAttachments(ctx context.Context, credential, csrf, to, body string, attachments []Attachment) (Message, error) {
	peer, err := nostr.PubKeyFromHex(to)
	if err != nil || peer.Hex() != to || !validMessageContent(body, attachments) {
		return Message{}, ErrPhoneMessage
	}
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return Message{}, err
	}
	defer release()
	session, id, _, err := s.phoneSession(ctx, a, credential)
	if err != nil {
		return Message{}, err
	}
	if !phoneCSRF(session, csrf) {
		return Message{}, ErrPhoneSession
	}
	codec := s.phoneCodec(a, id)
	attachments = append([]Attachment(nil), attachments...)
	if len(attachments) > 0 {
		unlock, err := acquireAttachment(ctx, a)
		if err != nil {
			return Message{}, err
		}
		defer unlock()
		for _, ref := range attachments {
			if err := codec.completeAttachment(ctx, a.db, ref); err != nil {
				return Message{}, err
			}
		}
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return Message{}, err
	}
	tags := append(nostr.Tags{{"nonce", hex.EncodeToString(nonce[:])}}, attachmentTags(attachments)...)
	rumor, wrap, err := prepareRecipientMessage(ctx, body, tags, id.Signer(), peer)
	if err != nil || rumor.PubKey != id.NostrPublicKey() {
		return Message{}, ErrStore
	}
	payload, err := json.Marshal(wrap)
	if err != nil {
		return Message{}, err
	}
	entry := phoneEntry{message: Message{ID: rumor.ID.Hex(), From: rumor.PubKey.Hex(), To: to, Body: body, Attachments: attachments, CreatedAt: int64(rumor.CreatedAt), Status: "queued"}, peer: to, outgoing: 1, payload: payload, next: time.Now().UnixMilli()}
	a.phoneEvidence.Lock()
	defer a.phoneEvidence.Unlock()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return Message{}, err
	}
	defer func() { _ = tx.Rollback() }()
	// Revocation racing preparation cannot authorize a new persisted send.
	var live int
	digest, _ := phoneDigest(credential)
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM phone_sessions WHERE digest=? AND guest=? AND expires>?", digest, session.Guest.PublicKey, time.Now().Unix()).Scan(&live); err != nil {
		return Message{}, err
	}
	if live != 1 {
		return Message{}, ErrPhoneSession
	}
	if err := codec.savePhoneEntry(ctx, tx, &entry, true); err != nil {
		return Message{}, err
	}
	if err := tx.Commit(); err != nil {
		return Message{}, err
	}
	select {
	case a.wake <- struct{}{}:
	default:
	}
	return entry.message, nil
}

func (s *Service) PhoneMessages(ctx context.Context, credential, peer string) ([]Message, error) {
	pub, err := nostr.PubKeyFromHex(peer)
	if err != nil || pub.Hex() != peer {
		return nil, ErrPhoneMessage
	}
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	session, id, _, err := s.phoneSession(ctx, a, credential)
	if err != nil {
		return nil, err
	}
	rows, err := a.db.QueryContext(ctx, "SELECT "+phoneColumns+" FROM phone_messages WHERE owner=? AND peer=? ORDER BY created DESC,id DESC LIMIT ?", session.Guest.PublicKey, peer, QueryLimit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	codec := s.phoneCodec(a, id)
	messages := make([]Message, 0)
	for rows.Next() {
		var entry phoneEntry
		if err := entry.scan(rows); err != nil {
			return nil, err
		}
		if err := codec.decodePhoneEntry(ctx, &entry); err != nil {
			return nil, err
		}
		messages = append(messages, codec.mailboxPresentation(entry.message, time.Now()))
	}
	slices.Reverse(messages)
	return messages, rows.Err()
}

// PhonePeer contains only the host and this identity's own conversations.
// A retained key is an on-computer delivery fact, not an online-browser claim.
type PhonePeer struct {
	PublicKey  string   `json:"public_key"`
	Name       string   `json:"name"`
	OnComputer bool     `json:"on_computer"`
	Host       bool     `json:"host"`
	Path       PathKind `json:"path,omitempty"`
	ObservedAt int64    `json:"observed_at,omitempty"`
	ExpiresAt  int64    `json:"expires_at,omitempty"`
}

func (s *Service) PhonePeers(ctx context.Context, credential string) ([]PhonePeer, error) {
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	session, _, _, err := s.phoneSession(ctx, a, credential)
	if err != nil {
		return nil, err
	}
	host := s.options.Identity.NostrPublicKey().Hex()
	peers := []PhonePeer{{PublicKey: host, OnComputer: true, Host: true}}
	rows, err := a.db.QueryContext(ctx, "SELECT peer FROM phone_messages WHERE owner=? GROUP BY peer ORDER BY max(created) DESC,peer LIMIT ?", session.Guest.PublicKey, QueryLimit)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var peer string
		if err := rows.Scan(&peer); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if peer != host {
			peers = append(peers, PhonePeer{PublicKey: peer})
		}
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return nil, err
	}
	for index := 1; index < len(peers); index++ {
		peer := &peers[index]
		var record string
		err := a.db.QueryRowContext(ctx, "SELECT record FROM phone_guests WHERE public=?", peer.PublicKey).Scan(&record)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		key, _, err := s.decodePhoneKey(ctx, peer.PublicKey, record)
		if err != nil {
			return nil, err
		}
		peer.Name, peer.OnComputer = key.Name, true
	}
	return peers, nil
}

func (s *Service) computerPath(ctx context.Context, peer string) (DeliveryPath, bool, error) {
	host, expected := s, s.hostScope
	if s.host != nil {
		host = s.host
	}
	a, ctx, release, err := host.acquireFor(ctx, expected)
	if err != nil {
		if s.host == nil && errors.Is(err, ErrUnavailable) {
			return DeliveryPath{}, false, nil
		}
		return DeliveryPath{}, false, err
	}
	defer release()
	_, err = host.heldPhone(ctx, a.db, peer)
	if errors.Is(err, sql.ErrNoRows) {
		return DeliveryPath{}, false, nil
	}
	if err != nil {
		return DeliveryPath{}, false, err
	}
	from := s.options.Identity.NostrPublicKey().Hex()
	return DeliveryPath{Kind: PathComputer, Deliver: func(ctx context.Context, to string, packet []byte) (DeliveryResult, error) {
		if to != peer {
			return DeliveryResult{}, ErrDeliveryPaths
		}
		return host.deliverComputer(ctx, a, from, to, packet)
	}}, true, nil
}

// This boundary is in-process only; peer protocols retain their secured sender
// checks. Each hop still verifies SDK authorship, recipient and durable commit.
func (s *Service) deliverComputer(ctx context.Context, a *invocation, from, to string, payload []byte) (DeliveryResult, error) {
	packet := bytes.Clone(payload)
	for step := 0; step < 3; step++ {
		var reply []byte
		var err error
		if to == s.options.Identity.NostrPublicKey().Hex() {
			public, parseErr := nostr.PubKeyFromHex(from)
			if parseErr != nil {
				return DeliveryResult{}, ErrStore
			}
			_, reply, err = s.receiveEvent(ctx, &public, packet, a, PathComputer)
		} else {
			reply, err = s.receivePhonePacket(ctx, a, to, from, packet, PathComputer)
		}
		if err != nil {
			return DeliveryResult{}, err
		}
		if len(reply) == 0 {
			return DeliveryResult{Acknowledged: true}, nil
		}
		packet = reply
		from, to = to, from
	}
	return DeliveryResult{}, ErrStore
}

func (s *Service) validatePhoneMessages(ctx context.Context, tx *sql.Tx, anchors map[internetMessageRef]struct{}) error {
	var total, queued int
	if err := tx.QueryRowContext(ctx, sharedMessageCounts).Scan(&total, &queued); err != nil {
		return err
	}
	if total > MaxMessages || queued > MaxQueued {
		return ErrStore
	}
	keys := map[string]*identity.Identity{}
	keyRows, err := tx.QueryContext(ctx, "SELECT public,record FROM phone_guests LIMIT ?", MaxPhoneGuests+1)
	if err != nil {
		return err
	}
	for keyRows.Next() {
		var pub, record string
		if err := keyRows.Scan(&pub, &record); err != nil {
			_ = keyRows.Close()
			return err
		}
		_, id, err := s.decodePhoneKey(ctx, pub, record)
		if err != nil {
			_ = keyRows.Close()
			return err
		}
		keys[pub] = id
	}
	err = keyRows.Err()
	_ = keyRows.Close()
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, "SELECT owner,"+phoneColumns+" FROM phone_messages LIMIT ?", MaxMessages+1)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var owner string
		var entry phoneEntry
		if err := rows.Scan(&owner, &entry.id, &entry.peer, &entry.created, &entry.status, &entry.outgoing, &entry.record, &entry.payload, &entry.next, &entry.attempts, &entry.receipt, &entry.receiptPending, &entry.receiptNext, &entry.completion, &entry.completionPending, &entry.completionNext); err != nil {
			return err
		}
		id := keys[owner]
		if id == nil {
			return ErrStore
		}
		codec := s.phoneCodec(nil, id)
		if err := codec.decodePhoneEntry(ctx, &entry); err != nil {
			return err
		}
		anchors[internetMessageRef{owner: owner, id: entry.message.ID}] = struct{}{}
		changed := false
		for i := range entry.message.Paths {
			if entry.message.Paths[i].Status == "attempting" {
				entry.message.Paths[i].complete("interrupted", 0)
				changed = true
			}
		}
		if changed {
			encoded, err := codec.encrypt(ctx, entry.message)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "UPDATE phone_messages SET record=? WHERE owner=? AND id=?", encoded, owner, entry.id); err != nil {
				return err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	var receipts, completions int
	if err := tx.QueryRowContext(ctx, `SELECT (SELECT coalesce(sum(pending),0) FROM receipt_outbox)+(SELECT coalesce(sum(receipt_pending),0) FROM phone_messages),(SELECT coalesce(sum(pending),0) FROM receipt_completions)+(SELECT coalesce(sum(completion_pending),0) FROM phone_messages)`).Scan(&receipts, &completions); err != nil {
		return err
	}
	if receipts > MaxQueued || completions > MaxQueued {
		return ErrStore
	}
	return nil
}
