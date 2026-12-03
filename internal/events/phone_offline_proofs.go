package events

import (
	"context"
	"database/sql"
	"encoding/json"

	"fiatjaf.com/nostr"
)

// Capture bounded encrypted phone rows, then release the sole SQL connection
// before SDK verification, matching the desktop proof export's ownership.
func (s *Service) exportPhoneOfflineProofs(ctx context.Context, a *invocation, rootRows int, proofs map[string]json.RawMessage, signature func(nostr.Event) bool) error {
	codecs, err := s.offlinePhoneCodecs(ctx, a, a.db)
	if err != nil {
		return err
	}
	type stored struct {
		owner, id, message, receipt string
		outgoing, pending           int
		next                        int64
	}
	rows, err := a.db.QueryContext(ctx, "SELECT owner,id,record,outgoing,receipt,receipt_pending,receipt_next FROM phone_messages WHERE receipt<>'' ORDER BY owner,id LIMIT ?", MaxMessages+1)
	if err != nil {
		return err
	}
	var records []stored
	for rows.Next() {
		var record stored
		if err := rows.Scan(&record.owner, &record.id, &record.message, &record.outgoing, &record.receipt, &record.pending, &record.next); err != nil {
			_ = rows.Close()
			return err
		}
		if len(records)+rootRows >= MaxMessages || len(record.message) > maxRecordBytes || len(record.receipt) > maxRecordBytes {
			_ = rows.Close()
			return ErrStore
		}
		records = append(records, record)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return err
	}
	for index, row := range records {
		if err := ctx.Err(); err != nil {
			return err
		}
		codec := codecs[row.owner]
		if codec == nil || codec == s {
			return ErrStore
		}
		message, err := codec.decrypt(ctx, row.id, row.message)
		if err != nil {
			return err
		}
		value, err := codec.decryptControlOutboxWith(ctx, row.id, row.receipt, row.pending, row.next, false, signature)
		records[index].message, records[index].receipt = "", ""
		if err != nil {
			return err
		}
		if err := codec.validateControlMessageBinding(value, false, messageControlBinding(message, row.outgoing)); err != nil {
			return err
		}
		for _, item := range value.Returns {
			if len(item.OfflineProof) == 0 {
				continue
			}
			var proof nostr.Event
			if json.Unmarshal(item.OfflineProof, &proof) != nil {
				return ErrStore
			}
			proofs[proof.ID.Hex()] = item.OfflineProof
		}
	}
	return nil
}

// Called under both evidence locks and the same transaction as desktop proof
// application. Any binding failure rolls back every actor's tentative updates.
func (s *Service) applyPhoneOfflineProofs(ctx context.Context, a *invocation, tx *sql.Tx, proofs []nostr.Event, rootPending int) (int, error) {
	codecs, err := s.offlinePhoneCodecs(ctx, a, tx)
	if err != nil {
		return 0, err
	}
	rows, err := tx.QueryContext(ctx, "SELECT owner,"+phoneColumns+" FROM phone_messages WHERE completion_pending>0 ORDER BY owner,id LIMIT ?", MaxQueued+1)
	if err != nil {
		return 0, err
	}
	type location struct{ row, item int }
	type owned struct {
		owner string
		codec *Service
		entry phoneEntry
	}
	var entries []owned
	wanted := make(map[string]location)
	total := rootPending
	for rows.Next() {
		var owner string
		var entry phoneEntry
		if err := rows.Scan(&owner, &entry.id, &entry.peer, &entry.created, &entry.status, &entry.outgoing, &entry.record, &entry.payload, &entry.next, &entry.attempts, &entry.receipt, &entry.receiptPending, &entry.receiptNext, &entry.completion, &entry.completionPending, &entry.completionNext); err != nil {
			_ = rows.Close()
			return 0, err
		}
		codec := codecs[owner]
		if codec == nil || codec == s {
			_ = rows.Close()
			return 0, ErrStore
		}
		if err := codec.decodePhoneEntry(ctx, &entry); err != nil {
			_ = rows.Close()
			return 0, err
		}
		total += entry.completionPending
		if total > MaxQueued {
			_ = rows.Close()
			return 0, ErrStore
		}
		for index, item := range entry.completions.Returns {
			if !item.Pending {
				continue
			}
			var wrap nostr.Event
			if json.Unmarshal(item.Packet, &wrap) != nil {
				_ = rows.Close()
				return 0, ErrStore
			}
			wanted[wrap.ID.Hex()] = location{len(entries), index}
		}
		entries = append(entries, owned{owner: owner, codec: codec, entry: entry})
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return 0, err
	}
	changed := make(map[int]bool)
	count := 0
	for _, proof := range proofs {
		at, ok := wanted[proof.Tags[1][1]]
		if !ok {
			continue
		}
		row := &entries[at.row]
		if proof.Tags[2][1] != row.owner {
			continue
		}
		value := &row.entry.completions
		item := &value.Returns[at.item]
		if proof.PubKey.Hex() != value.Recipient || proof.Tags[3][1] != value.MessageID || PathKind(proof.Tags[4][1]) != item.Kind {
			return 0, errReceipt
		}
		if item.Pending {
			item.Pending, item.Next = false, 0
			changed[at.row] = true
			count++
		}
	}
	for index := range changed {
		row := &entries[index]
		if err := row.codec.savePhoneEntry(ctx, tx, &row.entry, false); err != nil {
			return 0, err
		}
	}
	return count, nil
}
