package events

import (
	"context"
	"database/sql"
	"encoding/json"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/links/policy"
)

type internetReturnSourcesKey struct{}

// A committed parent supplies a routing hint only. The current transport still
// checks approval, policy and budgets. Missing or inactive hints use normal
// source fan-out; no endpoint is learned from an unverified packet.
func (s *Service) internetReturnSources(ctx context.Context, scope *invocation, offer ReceiptOffer) ([]string, error) {
	if s.internet == nil || offer.Kind != PathInternet {
		return nil, nil
	}
	a, ctx, release, err := s.acquireFor(ctx, scope)
	if err != nil {
		return nil, err
	}
	defer release()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	parent, class := offer.parent, uint8(internetClassReceipt)
	if !offer.completion {
		var record string
		var wrapped []byte
		if err := tx.QueryRowContext(ctx, "SELECT record,wrapped FROM messages WHERE id=?", offer.id).Scan(&record, &wrapped); err != nil {
			return nil, err
		}
		message, err := s.decrypt(ctx, offer.id, record)
		var event nostr.Event
		if err != nil || message.From != offer.Recipient || message.To != s.options.Identity.NostrPublicKey().Hex() || json.Unmarshal(wrapped, &event) != nil || !s.validOuter(event, false) || !hasRecipient(event.Tags, s.options.Identity.NostrPublicKey()) {
			return nil, ErrStore
		}
		parent, class = event.ID.Hex(), internetClassMessage
	}
	if !canonicalEventID(parent) {
		return nil, ErrStore
	}
	return s.internetParentSources(ctx, tx, "", offer.id, parent, class)
}

func (s *Service) internetParentSources(ctx context.Context, tx *sql.Tx, owner, id, parent string, class uint8) ([]string, error) {
	sources, err := s.inventorySources(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, "SELECT source,record FROM internet_seen WHERE id=? LIMIT ?", parent, policy.Internet().RetryTargets+1)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var result []string
	count := 0
	for rows.Next() {
		var source, encrypted string
		if err := rows.Scan(&source, &encrypted); err != nil {
			return nil, err
		}
		value, err := s.readInternetSeenRecord(ctx, parent, source, encrypted)
		count++
		if err != nil || count > policy.Internet().RetryTargets || sources[source] == "" || value.Owner != owner || value.MessageID != id || value.Class != 0 && value.Class != class {
			return nil, ErrStore
		}
		// Older authenticated journals had no class. They remain valid but
		// cannot supply this optimization; normal source fan-out still works.
		if value.Class == class && !value.Deferred && !value.Retry {
			result = append(result, sources[source])
		}
	}
	return result, rows.Err()
}

// Phone controls use the same authenticated source hints and fallback owner as
// desktop controls. No endpoint comes from a name, public packet or phone UI.
func (s *Service) phoneInternetReturnSources(ctx context.Context, scope *invocation, codec *Service, id, recipient string, offer receiptReturn, completion bool) ([]string, error) {
	if s.internet == nil || offer.Kind != PathInternet {
		return nil, nil
	}
	a, ctx, release, err := s.acquireFor(ctx, scope)
	if err != nil {
		return nil, err
	}
	defer release()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	owner := codec.options.Identity.NostrPublicKey().Hex()
	entry, err := codec.phoneEntry(ctx, tx, owner, id)
	if err != nil {
		return nil, err
	}
	parent, class := offer.ReceiptID, uint8(internetClassReceipt)
	if completion {
		if entry.outgoing != 1 || entry.message.From != owner || entry.message.To != recipient {
			return nil, ErrStore
		}
	} else {
		var event nostr.Event
		if entry.outgoing != 0 || entry.message.From != recipient || entry.message.To != owner || json.Unmarshal(entry.payload, &event) != nil || !codec.validOuter(event, false) || !hasRecipient(event.Tags, codec.options.Identity.NostrPublicKey()) {
			return nil, ErrStore
		}
		parent, class = event.ID.Hex(), internetClassMessage
	}
	if !canonicalEventID(parent) {
		return nil, ErrStore
	}
	return s.internetParentSources(ctx, tx, owner, id, parent, class)
}
