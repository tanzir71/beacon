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
)

func phoneReturn(value *receiptOutbox, kind PathKind) *receiptReturn {
	index := slices.IndexFunc(value.Returns, func(item receiptReturn) bool { return item.Kind == kind })
	if index < 0 {
		return nil
	}
	return &value.Returns[index]
}

func queuePhoneReceipt(ctx context.Context, codec *Service, entry *phoneEntry, rumor nostr.Event, arrival PathKind) ([]byte, error) {
	if entry.receipts.Marker == "" {
		entry.receipts = receiptOutbox{Marker: receiptOutboxMarker, MessageID: entry.message.ID, Recipient: entry.message.From}
	}
	item := phoneReturn(&entry.receipts, arrival)
	if item != nil && item.Consumed {
		return bytes.Clone(item.Packet), nil
	}
	if item == nil {
		if len(entry.receipts.Returns) >= MaxDeliveryPaths {
			return nil, nil
		}
		packet, err := codec.prepareReceipt(ctx, rumor, arrival)
		if err != nil {
			return nil, err
		}
		entry.receipts.Returns = append(entry.receipts.Returns, receiptReturn{Kind: arrival, Packet: packet})
		item = &entry.receipts.Returns[len(entry.receipts.Returns)-1]
	}
	if item.Generation == math.MaxInt64 {
		return nil, ErrStore
	}
	item.Generation++
	item.Pending = true
	item.Next = max(time.Now().UnixMilli(), int64(1))
	item.Mailboxes = nil
	packet := bytes.Clone(item.Packet)
	slices.SortFunc(entry.receipts.Returns, func(a, b receiptReturn) int { return strings.Compare(string(a.Kind), string(b.Kind)) })
	return packet, nil
}

func queuePhoneCompletion(ctx context.Context, codec *Service, entry *phoneEntry, receipt receiptBody, packetID string) ([]byte, error) {
	if entry.completions.Marker == "" {
		entry.completions = receiptOutbox{Marker: receiptCompletionOutboxMarker, MessageID: entry.message.ID, Recipient: entry.message.To}
	}
	item := phoneReturn(&entry.completions, receipt.Arrival)
	if item != nil && item.Pending && item.ReceiptID == packetID {
		return bytes.Clone(item.Packet), nil
	}
	if item == nil {
		if len(entry.completions.Returns) >= MaxDeliveryPaths {
			return nil, ErrStore
		}
		entry.completions.Returns = append(entry.completions.Returns, receiptReturn{Kind: receipt.Arrival})
		item = &entry.completions.Returns[len(entry.completions.Returns)-1]
	}
	if item.Generation == math.MaxInt64 {
		return nil, ErrStore
	}
	if len(item.Packet) == 0 || item.ReceiptID != packetID {
		packet, err := codec.prepareReceiptCompletion(ctx, receiptCompletionBody{Version: 1, MessageID: entry.message.ID, ReceiptID: packetID, Arrival: receipt.Arrival}, entry.message.To)
		if err != nil {
			return nil, err
		}
		item.Packet = packet
	}
	item.ReceiptID = packetID
	item.Generation++
	item.Pending = true
	item.Next = max(time.Now().UnixMilli(), int64(1))
	item.Mailboxes = nil
	packet := bytes.Clone(item.Packet)
	slices.SortFunc(entry.completions.Returns, func(a, b receiptReturn) int { return strings.Compare(string(a.Kind), string(b.Kind)) })
	return packet, nil
}

func (s *Service) receivePhonePacket(ctx context.Context, expected *invocation, owner, author string, payload []byte, arrival PathKind, checkpoints ...func(*sql.Tx) error) ([]byte, error) {
	if len(payload) == 0 || len(payload) > MaxPayloadBytes {
		return nil, ErrStore
	}
	if family, _ := arrival.policy(); family == "" || arrival == PathBundle {
		return nil, ErrDeliveryPaths
	}
	a, ctx, release, err := s.acquireFor(ctx, expected)
	if err != nil {
		return nil, err
	}
	defer release()
	id, err := s.heldPhone(ctx, a.db, owner)
	if err != nil {
		return nil, err
	}
	codec := s.phoneCodec(a, id)
	var wrap nostr.Event
	if json.Unmarshal(payload, &wrap) != nil {
		return nil, ErrStore
	}
	rumor, err := codec.unwrap(ctx, wrap)
	if err != nil {
		return nil, err
	}
	if rumor.PubKey.Hex() != author || !hasRecipient(rumor.Tags, id.NostrPublicKey()) {
		return nil, errReceipt
	}
	return s.consumePreparedPhone(ctx, a, codec, author, payload, arrival, wrap, rumor, checkpoints...)
}

// Only invocation-owned SDK-authenticated packets enter this boundary. Offline
// preflight reuses its exact result, preserving one transaction for data and
// progress without a second decryption or any transport callback.
func (s *Service) consumePreparedPhone(ctx context.Context, a *invocation, codec *Service, author string, payload []byte, arrival PathKind, wrap, rumor nostr.Event, checkpoints ...func(*sql.Tx) error) ([]byte, error) {
	id := codec.options.Identity
	owner := id.NostrPublicKey().Hex()
	if rumor.PubKey.Hex() != author || !hasRecipient(rumor.Tags, id.NostrPublicKey()) {
		return nil, errReceipt
	}
	a.phoneEvidence.Lock()
	defer a.phoneEvidence.Unlock()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var reply []byte
	var entry phoneEntry
	insert := false
	switch {
	case isReceiptCompletion(rumor):
		body, err := parseReceiptCompletion(rumor, id.NostrPublicKey())
		if err != nil {
			return nil, err
		}
		entry, err = codec.phoneEntry(ctx, tx, owner, body.MessageID)
		if err != nil {
			return nil, err
		}
		if entry.message.From != author || entry.message.To != owner {
			return nil, errReceipt
		}
		item := phoneReturn(&entry.receipts, body.Arrival)
		if item == nil {
			return nil, errReceipt
		}
		var receipt nostr.Event
		if json.Unmarshal(item.Packet, &receipt) != nil || receipt.ID.Hex() != body.ReceiptID {
			return nil, errReceipt
		}
		if arrival == PathBundle && len(item.OfflineProof) == 0 {
			item.OfflineProof, err = codec.prepareOfflineProof(ctx, body, wrap.ID.Hex(), entry.message.From)
			if err != nil {
				return nil, err
			}
		}
		item.Pending = false
		item.Next = 0
		item.Consumed = true
	case isReceipt(rumor):
		body, err := parseReceipt(rumor, id.NostrPublicKey())
		if err != nil {
			return nil, err
		}
		entry, err = codec.phoneEntry(ctx, tx, owner, body.MessageID)
		if err != nil {
			return nil, err
		}
		if entry.outgoing != 1 || entry.message.From != owner || entry.message.To != author {
			return nil, errReceipt
		}
		if body.Arrival == PathComputer {
			if _, err := s.heldPhone(ctx, tx, author); err != nil {
				return nil, errReceipt
			}
		}
		if !slices.ContainsFunc(entry.message.Receipts, func(r DeviceReceipt) bool { return r.Kind == body.Arrival }) {
			if len(entry.message.Receipts) >= MaxDeliveryPaths {
				return nil, errReceipt
			}
			at := max(time.Now().UnixMilli(), int64(1))
			entry.message.Receipts = append(entry.message.Receipts, DeviceReceipt{Kind: body.Arrival, ID: rumor.ID.Hex(), ReceivedAt: at})
			slices.SortFunc(entry.message.Receipts, func(a, b DeviceReceipt) int { return strings.Compare(string(a.Kind), string(b.Kind)) })
			if entry.message.Status != "delivered" {
				entry.message.Status = "delivered"
				entry.message.FirstPath = body.Arrival
				entry.message.Path, _ = body.Arrival.policy()
				entry.message.ConfirmedAt = at
			}
		}
		reply, err = queuePhoneCompletion(ctx, codec, &entry, body, wrap.ID.Hex())
		if err != nil {
			return nil, err
		}
	default:
		attachments, err := rumorAttachments(rumor)
		if err != nil {
			return nil, err
		}
		entry, err = codec.phoneEntry(ctx, tx, owner, rumor.ID.Hex())
		if errors.Is(err, sql.ErrNoRows) {
			family, _ := arrival.policy()
			if arrival == PathBundle {
				family = string(PathBundle)
			}
			entry = phoneEntry{message: Message{ID: rumor.ID.Hex(), From: author, To: owner, Body: rumor.Content, Attachments: attachments, CreatedAt: int64(rumor.CreatedAt), Status: "delivered", Path: family}, peer: author, payload: bytes.Clone(payload)}
			insert = true
		} else if err != nil {
			return nil, err
		}
		if entry.message.From != author || entry.message.To != owner || entry.message.Body != rumor.Content || !equalAttachments(entry.message.Attachments, attachments) || entry.message.CreatedAt != int64(rumor.CreatedAt) {
			return nil, ErrStore
		}
		reply, err = queuePhoneReceipt(ctx, codec, &entry, rumor, arrival)
		if err != nil {
			return nil, err
		}
	}
	if err := codec.savePhoneEntry(ctx, tx, &entry, insert); err != nil {
		return nil, err
	}
	for _, checkpoint := range checkpoints {
		if checkpoint != nil {
			if err := checkpoint(tx); err != nil {
				return nil, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if entry.releasedCapacity() {
		a.admissionReleased()
	}
	select {
	case a.wake <- struct{}{}:
	default:
	}
	return reply, nil
}
