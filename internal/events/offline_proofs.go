package events

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"sort"

	"fiatjaf.com/nostr"
)

// Each original message retains at most four return lanes. Passive proofs live
// inside those existing encrypted rows; they create no pending ACK queue.
const (
	MaxOfflineProofs     = MaxMessages * MaxDeliveryPaths
	MaxOfflineProofBytes = 768
	MaxOfflineProofData  = MaxOfflineProofs*(MaxOfflineProofBytes+1) + 128
	offlineProofDomain   = "beacon/offline-terminal/v1"
)

type offlineProofSet struct {
	Version int               `json:"version"`
	Proofs  []json.RawMessage `json:"proofs"`
}

func (s *Service) prepareOfflineProof(ctx context.Context, body receiptCompletionBody, packetID, recipient string) ([]byte, error) {
	if !canonicalEventID(packetID) {
		return nil, ErrStore
	}
	event := nostr.Event{Kind: 30078, CreatedAt: nostr.Now(), Tags: nostr.Tags{
		{"d", offlineProofDomain}, {"e", packetID}, {"p", recipient}, {"m", body.MessageID}, {"k", string(body.Arrival)},
	}, Content: ""}
	if err := s.options.Identity.Signer().SignEvent(ctx, &event); err != nil {
		return nil, err
	}
	data, err := json.Marshal(event)
	if err != nil || len(data) > MaxOfflineProofBytes {
		return nil, ErrStore
	}
	return data, nil
}

func parseOfflineProof(data []byte, signature func(nostr.Event) bool) (nostr.Event, error) {
	var event nostr.Event
	if len(data) == 0 || len(data) > MaxOfflineProofBytes || json.Unmarshal(data, &event) != nil || event.Kind != 30078 || event.CreatedAt < 0 || event.Content != "" || len(event.Tags) != 5 || event.ID != event.GetID() {
		return event, errReceipt
	}
	for index, key := range []string{"d", "e", "p", "m", "k"} {
		if len(event.Tags[index]) != 2 || event.Tags[index][0] != key {
			return event, errReceipt
		}
	}
	if family, _ := PathKind(event.Tags[4][1]).policy(); family == "" || event.Tags[0][1] != offlineProofDomain || !canonicalEventID(event.Tags[1][1]) || !canonicalEventID(event.Tags[2][1]) || !canonicalEventID(event.Tags[3][1]) {
		return event, errReceipt
	}
	canonical, err := json.Marshal(event)
	if err != nil || !bytes.Equal(data, canonical) || !signature(event) {
		return event, errReceipt
	}
	return event, nil
}

// ExportOfflineProofs returns retained SDK-signed terminal-consumption evidence.
// Callers must use the encrypted bundle's private metadata field. No queue is
// claimed or retired, and exact proofs remain available for lost-file recovery.
func (s *Service) ExportOfflineProofs(ctx context.Context) ([]byte, error) {
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	unlock, err := acquireOffline(ctx, a)
	if err != nil {
		return nil, err
	}
	defer unlock()
	type storedRow struct {
		id, record string
		pending    int
		next       int64
	}
	// Capture bounded encrypted rows without holding the sole SQL connection
	// over potentially many SDK signature checks. No caller bytes are retained.
	rows, err := a.db.QueryContext(ctx, "SELECT id,record,pending,next FROM receipt_outbox ORDER BY id LIMIT ?", MaxMessages+1)
	if err != nil {
		return nil, err
	}
	var stored []storedRow
	for rows.Next() {
		var row storedRow
		if err := rows.Scan(&row.id, &row.record, &row.pending, &row.next); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if len(row.record) > maxRecordBytes || len(stored) >= MaxMessages {
			_ = rows.Close()
			return nil, ErrStore
		}
		stored = append(stored, row)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return nil, err
	}
	verifier := newStartupVerifierWith(ctx, s.verifySignature)
	defer verifier.close()
	proofs := make(map[string]json.RawMessage)
	for index, row := range stored {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		value, err := s.decryptControlOutboxWith(ctx, row.id, row.record, row.pending, row.next, false, verifier.verify)
		stored[index].record = ""
		if err != nil {
			return nil, err
		}
		tx, err := a.db.BeginTx(ctx, nil)
		if err != nil {
			return nil, err
		}
		err = s.validateControlBinding(ctx, tx, value, false)
		_ = tx.Rollback()
		if err != nil {
			return nil, err
		}
		for _, item := range value.Returns {
			if len(item.OfflineProof) > 0 {
				var proof nostr.Event // The exact bytes were checked above.
				if json.Unmarshal(item.OfflineProof, &proof) != nil {
					return nil, ErrStore
				}
				proofs[proof.ID.Hex()] = item.OfflineProof
			}
		}
	}
	if err := s.exportPhoneOfflineProofs(ctx, a, len(stored), proofs, verifier.verify); err != nil {
		return nil, err
	}
	if err := verifier.finish(); err != nil {
		return nil, err
	}
	if len(proofs) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(proofs))
	for id := range proofs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	set := offlineProofSet{Version: 1, Proofs: make([]json.RawMessage, 0, len(ids))}
	for _, id := range ids {
		set.Proofs = append(set.Proofs, proofs[id])
	}
	data, err := json.Marshal(set)
	if err != nil || len(ids) > MaxOfflineProofs || len(data) > MaxOfflineProofData {
		return nil, ErrStore
	}
	return data, nil
}

func decodeOfflineProofSet(ctx context.Context, wire []byte, signature func(nostr.Event) bool) ([]nostr.Event, error) {
	if len(wire) > MaxOfflineProofData {
		return nil, errReceipt
	}
	decoder := json.NewDecoder(bytes.NewReader(wire))
	nextIs := func(want any) bool {
		token, err := decoder.Token()
		return err == nil && token == want
	}
	var set offlineProofSet
	if !nextIs(json.Delim('{')) || !nextIs("version") || decoder.Decode(&set.Version) != nil || set.Version != 1 || !nextIs("proofs") || !nextIs(json.Delim('[')) {
		return nil, errReceipt
	}
	set.Proofs = make([]json.RawMessage, 0)
	var proofs []nostr.Event
	previous := ""
	for decoder.More() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(proofs) >= MaxOfflineProofs {
			return nil, errReceipt
		}
		var raw json.RawMessage
		if decoder.Decode(&raw) != nil {
			return nil, errReceipt
		}
		proof, err := parseOfflineProof(raw, signature)
		if err != nil || proof.ID.Hex() <= previous {
			return nil, errReceipt
		}
		previous = proof.ID.Hex()
		proofs = append(proofs, proof)
		set.Proofs = append(set.Proofs, raw)
	}
	if !nextIs(json.Delim(']')) || !nextIs(json.Delim('}')) {
		return nil, errReceipt
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errReceipt
	}
	canonical, err := json.Marshal(set)
	if err != nil || !bytes.Equal(wire, canonical) {
		return nil, errReceipt
	}
	return proofs, nil
}

// ApplyOfflineProofs retires exact pending terminal packets only after their
// actual recipient's SDK signature and all message/lane bindings verify. It
// changes no chat/delivery facts and generates no further acknowledgement.
func (s *Service) ApplyOfflineProofs(ctx context.Context, wire []byte) (int, error) {
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return 0, err
	}
	defer release()
	unlock, err := acquireOffline(ctx, a)
	if err != nil {
		return 0, err
	}
	defer unlock()
	if len(wire) == 0 {
		return 0, ctx.Err()
	}
	verifier := newStartupVerifierWith(ctx, s.verifySignature)
	defer verifier.close()
	proofs, err := decodeOfflineProofSet(ctx, wire, verifier.verify)
	if err != nil {
		return 0, err
	}
	if err := verifier.finish(); err != nil {
		return 0, err
	}
	a.evidence.Lock()
	defer a.evidence.Unlock()
	a.phoneEvidence.Lock()
	defer a.phoneEvidence.Unlock()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, "SELECT id,record,pending,next FROM receipt_completions WHERE pending>0 ORDER BY id LIMIT ?", MaxQueued+1)
	if err != nil {
		return 0, err
	}
	var values []receiptOutbox
	type location struct{ row, item int }
	wanted := make(map[string]location)
	total := 0
	for rows.Next() {
		var id, encrypted string
		var pending int
		var next int64
		if err := rows.Scan(&id, &encrypted, &pending, &next); err != nil {
			_ = rows.Close()
			return 0, err
		}
		value, err := s.decryptControlOutbox(ctx, id, encrypted, pending, next, true)
		total += pending
		if err != nil || total > MaxQueued {
			_ = rows.Close()
			return 0, ErrStore
		}
		if err := s.validateControlBinding(ctx, tx, value, true); err != nil {
			_ = rows.Close()
			return 0, err
		}
		for index, item := range value.Returns {
			if item.Pending {
				var wrap nostr.Event
				if json.Unmarshal(item.Packet, &wrap) != nil {
					_ = rows.Close()
					return 0, ErrStore
				}
				wanted[wrap.ID.Hex()] = location{len(values), index}
			}
		}
		values = append(values, value)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return 0, err
	}
	changed, count := make(map[int]bool), 0
	for _, proof := range proofs {
		if proof.Tags[2][1] != s.options.Identity.NostrPublicKey().Hex() {
			continue
		}
		at, exists := wanted[proof.Tags[1][1]]
		if !exists {
			continue // Old/already consumed proofs cannot rearm or retire new work.
		}
		value := &values[at.row]
		item := &value.Returns[at.item]
		if proof.PubKey.Hex() != value.Recipient || proof.Tags[3][1] != value.MessageID || PathKind(proof.Tags[4][1]) != item.Kind {
			return 0, errReceipt
		}
		if item.Pending {
			item.Pending, item.Next = false, 0
			changed[at.row], count = true, count+1
		}
	}
	for index := range changed {
		if err := s.writeControlOutbox(ctx, tx, values[index], true); err != nil {
			return 0, err
		}
	}
	phoneCount, err := s.applyPhoneOfflineProofs(ctx, a, tx, proofs, total)
	if err != nil {
		return 0, err
	}
	count += phoneCount
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	if count > 0 {
		a.admissionReleased()
	}
	return count, nil
}
