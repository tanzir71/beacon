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

const receiptCompletionMarker = "beacon/receipt/consumed/v1"

type receiptCompletionBody struct {
	Version   int      `json:"version"`
	MessageID string   `json:"message_id"`
	ReceiptID string   `json:"receipt_id"`
	Arrival   PathKind `json:"arrival"`
}

func isReceiptCompletion(rumor nostr.Event) bool {
	for _, tag := range rumor.Tags {
		if len(tag) > 1 && tag[0] == "d" && strings.HasPrefix(tag[1], "beacon/receipt/consumed/") {
			return true
		}
	}
	return false
}

func parseReceiptCompletion(rumor nostr.Event, recipient nostr.PubKey) (receiptCompletionBody, error) {
	var body receiptCompletionBody
	if len(rumor.Content) > 384 || json.Unmarshal([]byte(rumor.Content), &body) != nil || body.Version != 1 || !canonicalEventID(body.MessageID) || !canonicalEventID(body.ReceiptID) {
		return body, errReceipt
	}
	if family, _ := body.Arrival.policy(); family == "" {
		return body, errReceipt
	}
	wire, err := json.Marshal(body)
	if err != nil || !bytes.Equal(wire, []byte(rumor.Content)) || len(rumor.Tags) != 3 {
		return body, errReceipt
	}
	for index, expected := range (nostr.Tags{{"d", receiptCompletionMarker}, {"e", body.MessageID}, {"p", recipient.Hex()}}) {
		if !slices.Equal(rumor.Tags[index], expected) {
			return body, errReceipt
		}
	}
	return body, nil
}

func (s *Service) prepareReceiptCompletion(ctx context.Context, body receiptCompletionBody, recipient string) ([]byte, error) {
	pub, err := nostr.PubKeyFromHex(recipient)
	if err != nil {
		return nil, ErrStore
	}
	content, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	_, wrap, err := prepareRecipientMessage(ctx, string(content), nostr.Tags{{"d", receiptCompletionMarker}, {"e", body.MessageID}}, s.options.Identity.Signer(), pub)
	if err != nil {
		return nil, err
	}
	packet, err := json.Marshal(wrap)
	if err != nil || len(packet) > maxReceiptPacketBytes {
		return nil, ErrStore
	}
	return packet, nil
}

// Queue only after receipt authorship/original-message binding has been checked,
// in the SAME transaction as its first delivered evidence. All work is local.
func (s *Service) queueReceiptCompletion(ctx context.Context, tx *sql.Tx, m Message, receipt receiptBody, receiptID string) ([]byte, error) {
	value, err := s.readControlOutbox(ctx, tx, m.ID, true)
	if errors.Is(err, sql.ErrNoRows) {
		var rows int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM receipt_completions").Scan(&rows); err != nil {
			return nil, err
		}
		if rows >= MaxMessages {
			return nil, ErrBusy
		}
		value = receiptOutbox{Marker: receiptCompletionOutboxMarker, MessageID: m.ID, Recipient: m.To}
	} else if err != nil {
		return nil, err
	}
	if value.Recipient != m.To || m.From != s.options.Identity.NostrPublicKey().Hex() || !canonicalEventID(receiptID) {
		return nil, ErrStore
	}
	index := slices.IndexFunc(value.Returns, func(item receiptReturn) bool { return item.Kind == receipt.Arrival })
	if index >= 0 && value.Returns[index].Pending && value.Returns[index].ReceiptID == receiptID {
		return bytes.Clone(value.Returns[index].Packet), nil
	}
	if index < 0 || !value.Returns[index].Pending {
		var pending int
		if err := tx.QueryRowContext(ctx, "SELECT (SELECT coalesce(sum(pending),0) FROM receipt_completions)+(SELECT coalesce(sum(completion_pending),0) FROM phone_messages)").Scan(&pending); err != nil {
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
		value.Returns = append(value.Returns, receiptReturn{Kind: receipt.Arrival})
		index = len(value.Returns) - 1
	}
	item := &value.Returns[index]
	if item.Generation == math.MaxInt64 {
		return nil, ErrStore
	}
	if item.ReceiptID != receiptID {
		packet, err := s.prepareReceiptCompletion(ctx, receiptCompletionBody{Version: 1, MessageID: m.ID, ReceiptID: receiptID, Arrival: receipt.Arrival}, m.To)
		if err != nil {
			return nil, err
		}
		item.Packet, item.ReceiptID = packet, receiptID
	}
	item.Generation++
	item.Pending, item.Next = true, max(time.Now().UnixMilli(), int64(1))
	packet := bytes.Clone(item.Packet)
	slices.SortFunc(value.Returns, func(a, b receiptReturn) int { return strings.Compare(string(a.Kind), string(b.Kind)) })
	if err := s.writeControlOutbox(ctx, tx, value, true); err != nil {
		return nil, err
	}
	return packet, nil
}

// A terminal control is proof by the ORIGINAL sender that the exact canonical
// recipient receipt was consumed. It never generates another queued control or
// chat. Manual file consumption may retain an immutable passive signed proof.
func (s *Service) receiveReceiptCompletion(ctx context.Context, a *invocation, rumor nostr.Event, packetID string, arrival PathKind, checkpoint func(*sql.Tx) error) error {
	body, err := parseReceiptCompletion(rumor, s.options.Identity.NostrPublicKey())
	if err != nil {
		return err
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	value, err := s.readReceiptOutbox(ctx, tx, body.MessageID)
	if errors.Is(err, sql.ErrNoRows) {
		return errReceipt
	}
	if err != nil {
		return err
	}
	if value.Recipient != rumor.PubKey.Hex() {
		return errReceipt
	}
	index := slices.IndexFunc(value.Returns, func(item receiptReturn) bool { return item.Kind == body.Arrival })
	if index < 0 {
		return errReceipt
	}
	item := &value.Returns[index]
	var packet nostr.Event
	if json.Unmarshal(item.Packet, &packet) != nil || packet.ID.Hex() != body.ReceiptID {
		return errReceipt
	}
	var encrypted string
	if err := tx.QueryRowContext(ctx, "SELECT record FROM messages WHERE id=?", body.MessageID).Scan(&encrypted); err != nil {
		return ErrStore
	}
	m, err := s.decrypt(ctx, body.MessageID, encrypted)
	if err != nil || m.From != rumor.PubKey.Hex() || m.To != s.options.Identity.NostrPublicKey().Hex() {
		return errReceipt
	}
	changed := false
	if arrival == PathBundle && len(item.OfflineProof) == 0 {
		item.OfflineProof, err = s.prepareOfflineProof(ctx, body, packetID, value.Recipient)
		if err != nil {
			return err
		}
		changed = true
	}
	if item.Consumed && !changed {
		return commitCheckpoint(tx, checkpoint)
	}
	released := item.Pending
	item.Pending, item.Next, item.Consumed = false, 0, true
	if err := s.writeReceiptOutbox(ctx, tx, value); err != nil {
		return err
	}
	if err := commitCheckpoint(tx, checkpoint); err != nil {
		return err
	}
	if released {
		a.admissionReleased()
	}
	return nil
}
