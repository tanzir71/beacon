package events

import (
	"context"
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
		if err != nil || count > policy.Internet().RetryTargets || sources[source] == "" || value.MessageID != offer.id || value.Class != 0 && value.Class != class {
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
