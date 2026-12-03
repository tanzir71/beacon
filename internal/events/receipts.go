package events

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/i18n"
)

const receiptMarker = "beacon/receipt/v1"

// DeviceReceipt records the first authenticated recipient confirmation per lane.
// ID identifies the signed rumor; ReceivedAt is this computer's observation time,
// not a timestamp asserted by a forwarding service. Callback history stays intact.
type DeviceReceipt struct {
	Kind       PathKind `json:"kind"`
	ID         string   `json:"id"`
	ReceivedAt int64    `json:"received_at"`
}

type receiptBody struct {
	Version   int      `json:"version"`
	MessageID string   `json:"message_id"`
	Arrival   PathKind `json:"arrival"`
}

var errReceipt = i18n.Errorf("message.errorTheMessageAuthorOrRecipientDoesNotMatch")

// ReceiveVia is the recipient boundary for a forwarding adapter that knows the
// actual arrival lane. The adapter must enforce policy and its source/I/O budget.
// It returns an SDK-encrypted recipient-signed receipt ONLY after durable commit.
// The same transaction queues a canonical return packet. Run retries it through
// the existing admitted paths; forwarding acceptance does not clear the outbox.
// Reoffering the original reuses that packet and invalidates stale completions.
// A forwarded receipt queues/returns one terminal consumption proof. Receiving
// that terminal proof never generates another control.
func (s *Service) ReceiveVia(ctx context.Context, arrival PathKind, payload []byte) ([]byte, error) {
	if family, _ := arrival.policy(); family == "" || arrival == PathBundle || arrival == PathComputer {
		return nil, ErrDeliveryPaths
	}
	_, receipt, err := s.receiveEvent(ctx, nil, payload, nil, arrival)
	return receipt, err
}

func isReceipt(rumor nostr.Event) bool {
	for _, tag := range rumor.Tags {
		if len(tag) > 1 && tag[0] == "d" && strings.HasPrefix(tag[1], "beacon/receipt/") {
			return true
		}
	}
	return false
}

func canonicalEventID(id string) bool {
	if len(id) != 64 || strings.ToLower(id) != id {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

func (s *Service) prepareReceipt(ctx context.Context, original nostr.Event, arrival PathKind) ([]byte, error) {
	content, err := json.Marshal(receiptBody{Version: 1, MessageID: original.ID.Hex(), Arrival: arrival})
	if err != nil {
		return nil, err
	}
	_, wrap, err := prepareRecipientMessage(ctx, string(content), nostr.Tags{{"d", receiptMarker}, {"e", original.ID.Hex()}}, s.options.Identity.Signer(), original.PubKey)
	if err != nil {
		return nil, err
	}
	packet, err := json.Marshal(wrap)
	if err != nil || len(packet) > MaxPayloadBytes {
		return nil, ErrStore
	}
	return packet, nil
}

func parseReceipt(rumor nostr.Event, recipient nostr.PubKey) (receiptBody, error) {
	var body receiptBody
	if len(rumor.Content) > 256 || json.Unmarshal([]byte(rumor.Content), &body) != nil || body.Version != 1 || !canonicalEventID(body.MessageID) {
		return body, errReceipt
	}
	if family, _ := body.Arrival.policy(); family == "" {
		return body, errReceipt
	}
	canonical, err := json.Marshal(body)
	if err != nil || !bytes.Equal(canonical, []byte(rumor.Content)) || len(rumor.Tags) != 3 {
		return body, errReceipt
	}
	// A closed, versioned control format rejects duplicate/ambiguous bindings.
	for index, expected := range (nostr.Tags{{"d", receiptMarker}, {"e", body.MessageID}, {"p", recipient.Hex()}}) {
		if !slices.Equal(rumor.Tags[index], expected) {
			return body, errReceipt
		}
	}
	return body, nil
}

func (s *Service) receiveReceipt(ctx context.Context, a *invocation, rumor nostr.Event, packetID string, arrival PathKind, checkpoint func(*sql.Tx) error) ([]byte, error) {
	body, err := parseReceipt(rumor, s.options.Identity.NostrPublicKey())
	if err != nil {
		return nil, err
	}
	a.evidence.Lock()
	defer a.evidence.Unlock()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var encrypted string
	var outgoing int
	if err := tx.QueryRowContext(ctx, "SELECT record,outgoing FROM messages WHERE id=?", body.MessageID).Scan(&encrypted, &outgoing); err != nil {
		if err == sql.ErrNoRows {
			return nil, errReceipt
		}
		return nil, err
	}
	m, err := s.decrypt(ctx, body.MessageID, encrypted)
	if err != nil {
		return nil, err
	}
	if outgoing != 1 || m.From != s.options.Identity.NostrPublicKey().Hex() || m.To != rumor.PubKey.Hex() {
		return nil, errReceipt
	}
	if body.Arrival == PathComputer {
		if _, err := s.heldPhone(ctx, tx, m.To); err != nil {
			return nil, errReceipt
		}
	}
	if !slices.ContainsFunc(m.Receipts, func(value DeviceReceipt) bool { return value.Kind == body.Arrival }) {
		if len(m.Receipts) >= MaxDeliveryPaths {
			return nil, errReceipt
		}
		at := max(time.Now().UnixMilli(), int64(1))
		m.Receipts = append(m.Receipts, DeviceReceipt{Kind: body.Arrival, ID: rumor.ID.Hex(), ReceivedAt: at})
		slices.SortFunc(m.Receipts, func(a, b DeviceReceipt) int { return strings.Compare(string(a.Kind), string(b.Kind)) })
		if m.Status != "delivered" {
			m.Status, m.FirstPath, m.ConfirmedAt = "delivered", body.Arrival, at
			m.Path, _ = body.Arrival.policy()
		}
		encoded, err := s.encrypt(ctx, m)
		if err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE messages SET status=?,record=? WHERE id=?", m.Status, encoded, m.ID); err != nil {
			return nil, err
		}
	}
	var reply []byte
	if arrival != "" {
		reply, err = s.queueReceiptCompletion(ctx, tx, m, body, packetID)
		if err != nil {
			return nil, err
		}
	}
	if err := commitCheckpoint(tx, checkpoint); err != nil {
		return nil, err
	}
	return reply, nil
}

func validReceipts(m Message) bool {
	if len(m.Receipts) > MaxDeliveryPaths || m.ConfirmedAt < 0 || m.ConfirmedAt > 0 && (m.Status != "delivered" || m.FirstPath == "") {
		return false
	}
	for index, value := range m.Receipts {
		family, _ := value.Kind.policy()
		if family == "" || !canonicalEventID(value.ID) || value.ReceivedAt <= 0 || m.Status != "delivered" || index > 0 && value.Kind <= m.Receipts[index-1].Kind {
			return false
		}
	}
	return true
}
