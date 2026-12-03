package events

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"

	"fiatjaf.com/nostr"
)

type phoneRowsQuery interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func (s *Service) offlinePhoneCodecs(ctx context.Context, a *invocation, q phoneRowsQuery) (map[string]*Service, error) {
	rows, err := q.QueryContext(ctx, "SELECT public,record FROM phone_guests ORDER BY public LIMIT ?", MaxPhoneGuests+1)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	codecs := map[string]*Service{s.options.Identity.NostrPublicKey().Hex(): s}
	for rows.Next() {
		var public, record string
		if err := rows.Scan(&public, &record); err != nil {
			return nil, err
		}
		if len(codecs) > MaxPhoneGuests {
			return nil, ErrStore
		}
		if codecs[public] != nil {
			return nil, ErrStore
		}
		_, key, err := s.decodePhoneKey(ctx, public, record)
		if err != nil {
			return nil, err
		}
		codecs[public] = s.phoneCodec(a, key)
	}
	return codecs, rows.Err()
}

func (s *Service) offlinePhonePackets(ctx context.Context, a *invocation, tx *sql.Tx, packets map[string][]byte, signature func(nostr.Event) bool, collect func(*Service, Message)) error {
	var total, queued, receipts, completions int
	if err := tx.QueryRowContext(ctx, sharedMessageCounts).Scan(&total, &queued); err != nil {
		return err
	}
	if err := tx.QueryRowContext(ctx, `SELECT (SELECT coalesce(sum(pending),0) FROM receipt_outbox)+(SELECT coalesce(sum(receipt_pending),0) FROM phone_messages),(SELECT coalesce(sum(pending),0) FROM receipt_completions)+(SELECT coalesce(sum(completion_pending),0) FROM phone_messages)`).Scan(&receipts, &completions); err != nil {
		return err
	}
	if total > MaxMessages || queued > MaxQueued || receipts < 0 || receipts > MaxQueued || completions < 0 || completions > MaxQueued {
		return ErrStore
	}
	codecs, err := s.offlinePhoneCodecs(ctx, a, tx)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, "SELECT owner,"+phoneColumns+" FROM phone_messages WHERE (outgoing=1 AND status='queued') OR receipt_pending>0 OR completion_pending>0 ORDER BY owner,id LIMIT ?", 3*MaxQueued+1)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	add := func(payload []byte) error {
		var wrap nostr.Event
		if json.Unmarshal(payload, &wrap) != nil {
			return ErrStore
		}
		if old, ok := packets[wrap.ID.Hex()]; ok && !bytes.Equal(old, payload) {
			return ErrStore
		}
		packets[wrap.ID.Hex()] = bytes.Clone(payload)
		return nil
	}
	count := 0
	for rows.Next() {
		var owner string
		var entry phoneEntry
		if err := rows.Scan(&owner, &entry.id, &entry.peer, &entry.created, &entry.status, &entry.outgoing, &entry.record, &entry.payload, &entry.next, &entry.attempts, &entry.receipt, &entry.receiptPending, &entry.receiptNext, &entry.completion, &entry.completionPending, &entry.completionNext); err != nil {
			return err
		}
		count++
		if count > 3*MaxQueued {
			return ErrStore
		}
		codec := codecs[owner]
		if codec == nil {
			return ErrStore
		}
		if err := codec.decodePhoneEntryWith(ctx, &entry, signature); err != nil {
			return err
		}
		if entry.outgoing == 1 && entry.message.Status == "queued" {
			if err := add(entry.payload); err != nil {
				return err
			}
			collect(codec, entry.message)
		}
		for _, value := range []receiptOutbox{entry.receipts, entry.completions} {
			for _, item := range value.Returns {
				if item.Pending {
					if err := add(item.Packet); err != nil {
						return err
					}
				}
			}
		}
	}
	return rows.Err()
}
