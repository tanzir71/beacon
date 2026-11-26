package events

import (
	"context"
	"database/sql"
	"errors"

	"fiatjaf.com/nostr"
)

// Recheck an exact authenticated source fact after a live commit. A discovery or
// pending control replay is not consumed membership and must still be fetched.
func (s *Service) internetCheckpointConsumed(ctx context.Context, endpoint string, id nostr.ID, scope *invocation) (bool, error) {
	if !validInventoryEndpoint(endpoint) {
		return false, ErrStore
	}
	a, ctx, release, err := s.acquireFor(ctx, scope)
	if err != nil {
		return false, err
	}
	defer release()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	sources, err := s.inventorySources(ctx, tx)
	if err != nil {
		return false, err
	}
	var source string
	for key, url := range sources {
		if url == endpoint {
			source = key
		}
	}
	if source == "" {
		return false, nil
	}
	var record string
	err = tx.QueryRowContext(ctx, "SELECT record FROM internet_seen WHERE id=? AND source=?", id.Hex(), source).Scan(&record)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	item, err := s.readInternetSeen(ctx, id.Hex(), source, record)
	return err == nil && !item.deferred, err
}
