package events

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strings"
	"time"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/i18n"
)

const receiptOutboxMarker = "beacon/events/receipt-outbox/v1"
const maxReceiptPacketBytes = 4096

// ReceiptOffer is a private copy and an invocation-bound completion lease.
// Kind describes original arrival, not the policy for returning the control.
type ReceiptOffer struct {
	Recipient     string
	Payload       []byte
	Kind          PathKind
	NextAttemptAt int64
	id            string
	kind          PathKind
	generation    int64
	scope         *invocation
}

type receiptReturn struct {
	Kind       PathKind `json:"kind"`
	Packet     []byte   `json:"packet"`
	Generation int64    `json:"generation"`
	Pending    bool     `json:"pending"`
	Next       int64    `json:"next"`
}

type receiptOutbox struct {
	Marker    string          `json:"marker"`
	MessageID string          `json:"message_id"`
	Recipient string          `json:"recipient"`
	Returns   []receiptReturn `json:"returns"`
}

func (value receiptOutbox) index() (pending int, next int64) {
	for _, item := range value.Returns {
		if item.Pending {
			pending++
			if next == 0 || item.Next < next {
				next = item.Next
			}
		}
	}
	return pending, next
}

func (s *Service) decryptReceiptOutbox(ctx context.Context, id, encrypted string, pending int, next int64) (receiptOutbox, error) {
	var value receiptOutbox
	if len(encrypted) > maxRecordBytes {
		return value, ErrStore
	}
	plain, err := s.options.Identity.Signer().Decrypt(ctx, encrypted, s.options.Identity.NostrPublicKey())
	if err != nil || json.Unmarshal([]byte(plain), &value) != nil || value.Marker != receiptOutboxMarker || value.MessageID != id || !canonicalEventID(id) || len(value.Returns) == 0 || len(value.Returns) > MaxDeliveryPaths {
		return receiptOutbox{}, ErrStore
	}
	pub, err := nostr.PubKeyFromHex(value.Recipient)
	if err != nil || pub.Hex() != value.Recipient {
		return receiptOutbox{}, ErrStore
	}
	for index, item := range value.Returns {
		family, _ := item.Kind.policy()
		var wrap nostr.Event
		if family == "" || index > 0 && item.Kind <= value.Returns[index-1].Kind || item.Generation <= 0 || item.Pending && item.Next <= 0 || !item.Pending && item.Next != 0 || len(item.Packet) == 0 || len(item.Packet) > maxReceiptPacketBytes || json.Unmarshal(item.Packet, &wrap) != nil || !s.validOuter(wrap, false) || !hasRecipient(wrap.Tags, pub) {
			return receiptOutbox{}, ErrStore
		}
	}
	actualPending, actualNext := value.index()
	if actualPending != pending || actualNext != next {
		return receiptOutbox{}, ErrStore
	}
	return value, nil
}

func (s *Service) writeReceiptOutbox(ctx context.Context, tx *sql.Tx, value receiptOutbox) error {
	plain, err := json.Marshal(value)
	if err != nil {
		return err
	}
	encrypted, err := s.options.Identity.Signer().Encrypt(ctx, string(plain), s.options.Identity.NostrPublicKey())
	if err != nil || len(encrypted) > maxRecordBytes {
		return ErrStore
	}
	pending, next := value.index()
	_, err = tx.ExecContext(ctx, `INSERT INTO receipt_outbox(id,record,pending,next) VALUES(?,?,?,?) ON CONFLICT(id) DO UPDATE SET record=excluded.record,pending=excluded.pending,next=excluded.next`, value.MessageID, encrypted, pending, next)
	return err
}

func (s *Service) readReceiptOutbox(ctx context.Context, tx *sql.Tx, id string) (receiptOutbox, error) {
	var encrypted string
	var pending int
	var next int64
	if err := tx.QueryRowContext(ctx, "SELECT record,pending,next FROM receipt_outbox WHERE id=?", id).Scan(&encrypted, &pending, &next); err != nil {
		return receiptOutbox{}, err
	}
	return s.decryptReceiptOutbox(ctx, id, encrypted, pending, next)
}

func (s *Service) queueReceipt(ctx context.Context, tx *sql.Tx, m Message, rumor nostr.Event, kind PathKind) ([]byte, error) {
	value, err := s.readReceiptOutbox(ctx, tx, m.ID)
	if errors.Is(err, sql.ErrNoRows) {
		var rows int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM receipt_outbox").Scan(&rows); err != nil {
			return nil, err
		}
		if rows >= MaxMessages {
			return nil, ErrBusy
		}
		value = receiptOutbox{Marker: receiptOutboxMarker, MessageID: m.ID, Recipient: m.From}
	} else if err != nil {
		return nil, err
	}
	if value.Recipient != m.From || m.To != s.options.Identity.NostrPublicKey().Hex() {
		return nil, ErrStore
	}
	index := slices.IndexFunc(value.Returns, func(item receiptReturn) bool { return item.Kind == kind })
	if index < 0 || !value.Returns[index].Pending {
		var pending int
		if err := tx.QueryRowContext(ctx, "SELECT coalesce(sum(pending),0) FROM receipt_outbox").Scan(&pending); err != nil {
			return nil, err
		}
		if pending >= MaxQueued {
			return nil, ErrBusy
		}
	}
	if index < 0 {
		if len(value.Returns) >= MaxDeliveryPaths {
			return nil, ErrStore
		}
		packet, err := s.prepareReceipt(ctx, rumor, kind)
		if err != nil {
			return nil, err
		}
		if len(packet) > maxReceiptPacketBytes {
			return nil, ErrStore
		}
		value.Returns = append(value.Returns, receiptReturn{Kind: kind, Packet: packet})
		index = len(value.Returns) - 1
	}
	item := &value.Returns[index]
	if item.Generation == math.MaxInt64 {
		return nil, ErrStore
	}
	item.Generation++
	item.Pending, item.Next = true, max(time.Now().UnixMilli(), int64(1))
	packet := bytes.Clone(item.Packet)
	slices.SortFunc(value.Returns, func(a, b receiptReturn) int { return strings.Compare(string(a.Kind), string(b.Kind)) })
	if err := s.writeReceiptOutbox(ctx, tx, value); err != nil {
		return nil, err
	}
	return packet, nil
}

func (s *Service) validateReceiptOutbox(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, "SELECT id,record,pending,next FROM receipt_outbox LIMIT ?", MaxMessages+1)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	count, totalPending := 0, 0
	for rows.Next() {
		var id, encrypted string
		var pending int
		var next int64
		if err := rows.Scan(&id, &encrypted, &pending, &next); err != nil {
			return err
		}
		value, err := s.decryptReceiptOutbox(ctx, id, encrypted, pending, next)
		if err != nil {
			return err
		}
		count++
		totalPending += pending
		if count > MaxMessages || totalPending > MaxQueued {
			return ErrStore
		}
		var record string
		if err := tx.QueryRowContext(ctx, "SELECT record FROM messages WHERE id=?", id).Scan(&record); err != nil {
			return ErrStore
		}
		m, err := s.decrypt(ctx, id, record)
		if err != nil || m.From != value.Recipient || m.To != s.options.Identity.NostrPublicKey().Hex() {
			return ErrStore
		}
	}
	return rows.Err()
}

// PendingReceipts returns at most QueryLimit independent, private copies. Due
// times are persisted: selecting a snapshot does not itself claim or send work.
func (s *Service) PendingReceipts(ctx context.Context) ([]ReceiptOffer, error) {
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	rows, err := a.db.QueryContext(ctx, "SELECT id,record,pending,next FROM receipt_outbox WHERE pending>0 ORDER BY next,id LIMIT ?", QueryLimit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	offers := make([]ReceiptOffer, 0)
	for len(offers) < QueryLimit && rows.Next() {
		var id, encrypted string
		var pending int
		var next int64
		if err := rows.Scan(&id, &encrypted, &pending, &next); err != nil {
			return nil, err
		}
		value, err := s.decryptReceiptOutbox(ctx, id, encrypted, pending, next)
		if err != nil {
			return nil, err
		}
		for _, item := range value.Returns {
			if item.Pending && len(offers) < QueryLimit {
				offers = append(offers, ReceiptOffer{Recipient: value.Recipient, Payload: bytes.Clone(item.Packet), Kind: item.Kind, NextAttemptAt: item.Next, id: id, kind: item.Kind, generation: item.Generation, scope: a})
			}
		}
	}
	return offers, rows.Err()
}

// AcknowledgeReceipt retires a return ONLY after the original sender consumed it.
// Relay/forwarding acceptance is insufficient. The signed packet remains stored
// for duplicate originals. Stale generations/invocations cannot clear newer work.
func (s *Service) AcknowledgeReceipt(ctx context.Context, offer ReceiptOffer) (bool, error) {
	if offer.scope == nil {
		return false, ErrStore
	}
	a, ctx, release, err := s.acquireFor(ctx, offer.scope)
	if err != nil {
		return false, err
	}
	defer release()
	return s.updateReceiptOffer(ctx, a, offer, true)
}

func (s *Service) updateReceiptOffer(ctx context.Context, a *invocation, offer ReceiptOffer, acknowledged bool) (bool, error) {
	if offer.Kind != offer.kind {
		return false, ErrStore
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	value, err := s.readReceiptOutbox(ctx, tx, offer.id)
	if err != nil {
		return false, err
	}
	index := slices.IndexFunc(value.Returns, func(item receiptReturn) bool { return item.Kind == offer.Kind })
	if index < 0 || value.Recipient != offer.Recipient {
		return false, ErrStore
	}
	item := &value.Returns[index]
	if !item.Pending || item.Generation != offer.generation {
		return false, nil
	}
	if acknowledged {
		item.Pending, item.Next = false, 0
	} else {
		if item.Next > time.Now().UnixMilli() {
			return false, nil
		}
		item.Next = time.Now().Add(4 * time.Second).UnixMilli()
	}
	if err := s.writeReceiptOutbox(ctx, tx, value); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) retryReceipt(ctx context.Context, a *invocation) error {
	if s.options.Deliver == nil && s.options.Paths == nil {
		return nil
	}
	var id, encrypted string
	var pending int
	var next int64
	err := a.db.QueryRowContext(ctx, "SELECT id,record,pending,next FROM receipt_outbox WHERE pending>0 AND next<=? ORDER BY next,id LIMIT 1", time.Now().UnixMilli()).Scan(&id, &encrypted, &pending, &next)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	value, err := s.decryptReceiptOutbox(ctx, id, encrypted, pending, next)
	if err != nil {
		return err
	}
	var offer ReceiptOffer
	for _, item := range value.Returns {
		if item.Pending && item.Next == next {
			offer = ReceiptOffer{Recipient: value.Recipient, Payload: bytes.Clone(item.Packet), Kind: item.Kind, NextAttemptAt: item.Next, id: id, kind: item.Kind, generation: item.Generation, scope: a}
			break
		}
	}
	claimed, err := s.updateReceiptOffer(ctx, a, offer, false)
	if err != nil || !claimed {
		return err
	}
	attemptCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	paths, err := s.deliveryPaths(attemptCtx, offer.Recipient)
	if err != nil {
		return err
	}
	results, join := startPathOffers(attemptCtx, paths, offer.Recipient, offer.Payload)
	defer join()
	var saveErr error
	for range paths {
		result := <-results
		if ctx.Err() == nil && saveErr == nil && result.err == nil && result.result.Acknowledged {
			_, saveErr = s.updateReceiptOffer(ctx, a, offer, true)
			if saveErr != nil {
				cancel()
			}
		}
	}
	return i18n.Join(ctx.Err(), saveErr)
}
