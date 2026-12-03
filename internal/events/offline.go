package events

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"sort"

	"fiatjaf.com/nostr"
)

// OfflineEvents snapshots every queued outgoing original and pending receipt or
// terminal return, independently of UI query limits and live retry due times.
// One invocation-bound SQL transaction supplies a consistent, bounded snapshot;
// no lease, acknowledgement, delivery state or retry schedule changes. Callers
// own the returned ciphertext bytes. Any error discards the entire snapshot.
func (s *Service) OfflineEvents(ctx context.Context) ([][]byte, error) {
	content, err := s.offlineSnapshot(ctx, false)
	return content.CiphertextEvents, err
}

// OfflineContent keeps selected original packets and their available encrypted
// attachment bytes in one database snapshot. Missing files leave their sealed
// references intact; a cleared or incomplete local file cannot be exported.
type OfflineContent struct {
	CiphertextEvents   [][]byte
	AttachmentFiles    [][]byte
	MissingAttachments int
}

func (s *Service) OfflineSnapshot(ctx context.Context) (OfflineContent, error) {
	return s.offlineSnapshot(ctx, true)
}

func (s *Service) offlineSnapshot(ctx context.Context, files bool) (result OfflineContent, err error) {
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return OfflineContent{}, err
	}
	defer release()
	unlock, err := acquireOffline(ctx, a)
	if err != nil {
		return OfflineContent{}, err
	}
	defer unlock()
	if files {
		unlockFiles, err := acquireAttachment(ctx, a)
		if err != nil {
			return OfflineContent{}, err
		}
		defer unlockFiles()
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return OfflineContent{}, err
	}
	defer func() { _ = tx.Rollback() }()
	verifier := newStartupVerifierWith(ctx, s.verifySignature)
	defer verifier.close()
	packets := make(map[string][]byte)
	var sources []offlineAttachmentSource
	collect := func(codec *Service, message Message) {
		if files && len(message.Attachments) > 0 {
			sources = append(sources, offlineAttachmentSource{codec, message})
		}
	}
	if err := s.offlineOriginals(ctx, tx, packets, verifier.verify, collect); err != nil {
		return OfflineContent{}, err
	}
	for _, completion := range []bool{false, true} {
		if err := s.offlineControls(ctx, tx, packets, completion, verifier.verify); err != nil {
			return OfflineContent{}, err
		}
	}
	if err := s.offlinePhonePackets(ctx, a, tx, packets, verifier.verify, collect); err != nil {
		return OfflineContent{}, err
	}
	if err := ctx.Err(); err != nil {
		return OfflineContent{}, err
	}
	if err := verifier.finish(); err != nil {
		return OfflineContent{}, err
	}
	if files {
		result.AttachmentFiles, result.MissingAttachments, err = exportOfflineAttachments(ctx, tx, sources)
		if err != nil {
			return OfflineContent{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return OfflineContent{}, err
	}
	ids := make([]string, 0, len(packets))
	for id := range packets {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	result.CiphertextEvents = make([][]byte, 0, len(ids))
	for _, id := range ids {
		result.CiphertextEvents = append(result.CiphertextEvents, packets[id])
	}
	return result, nil
}

func (s *Service) offlineOriginals(ctx context.Context, tx *sql.Tx, packets map[string][]byte, signature func(nostr.Event) bool, collect func(*Service, Message)) error {
	rows, err := tx.QueryContext(ctx, "SELECT id,peer,record,wrapped FROM messages WHERE outgoing=1 AND status='queued' ORDER BY id LIMIT ?", MaxQueued+1)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	count := 0
	for rows.Next() {
		var id, peer, record string
		var payload []byte
		if err := rows.Scan(&id, &peer, &record, &payload); err != nil {
			return err
		}
		count++
		m, err := s.decrypt(ctx, id, record)
		if err != nil || count > MaxQueued || !canonicalEventID(id) || m.From != s.options.Identity.NostrPublicKey().Hex() || m.To != peer || m.Status != "queued" {
			return ErrStore
		}
		pub, err := nostr.PubKeyFromHex(peer)
		var wrap nostr.Event
		if err != nil || pub.Hex() != peer || len(payload) == 0 || len(payload) > MaxPayloadBytes || json.Unmarshal(payload, &wrap) != nil || !s.validOuterWith(wrap, false, signature) || !hasRecipient(wrap.Tags, pub) {
			return ErrStore
		}
		packets[wrap.ID.Hex()] = bytes.Clone(payload)
		collect(s, m)
	}
	return rows.Err()
}

func (s *Service) offlineControls(ctx context.Context, tx *sql.Tx, packets map[string][]byte, completion bool, signature func(nostr.Event) bool) error {
	query := "SELECT id,record,pending,next FROM receipt_outbox WHERE pending>0 ORDER BY id LIMIT ?"
	if completion {
		query = "SELECT id,record,pending,next FROM receipt_completions WHERE pending>0 ORDER BY id LIMIT ?"
	}
	rows, err := tx.QueryContext(ctx, query, MaxQueued+1)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	count := 0
	for rows.Next() {
		var id, encrypted string
		var pending int
		var next int64
		if err := rows.Scan(&id, &encrypted, &pending, &next); err != nil {
			return err
		}
		value, err := s.decryptControlOutboxWith(ctx, id, encrypted, pending, next, completion, signature)
		if err != nil {
			return err
		}
		count += pending
		if count > MaxQueued {
			return ErrStore
		}
		if err := s.validateControlBinding(ctx, tx, value, completion); err != nil {
			return err
		}
		for _, item := range value.Returns {
			if item.Pending {
				// The bounded verifier must finish every signature before this
				// invocation commits or returns any of these independent bytes.
				var wrap nostr.Event
				if err := json.Unmarshal(item.Packet, &wrap); err != nil {
					return ErrStore
				}
				packets[wrap.ID.Hex()] = bytes.Clone(item.Packet)
			}
		}
	}
	return rows.Err()
}
