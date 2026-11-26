package events

import "context"

// A cursor retains immutable local facts, never a transaction, rows, connection
// or request slot. Its source and upper-ID fence belong to one exact store Run.
const internetInventoryPageSize = 128

type internetInventoryCursor struct {
	scope    *invocation
	source   string
	high     string
	after    string
	count    int
	capacity int
	done     bool
}

func (s *Service) beginInternetInventory(ctx context.Context, endpoint string, expected *invocation) (*internetInventoryCursor, error) {
	if !validInventoryEndpoint(endpoint) {
		return nil, ErrStore
	}
	a, ctx, release, err := s.acquireFor(ctx, expected)
	if err != nil {
		return nil, err
	}
	defer release()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	sources, err := s.inventorySources(ctx, tx)
	if err != nil {
		return nil, err
	}
	cursor := &internetInventoryCursor{scope: a}
	for id, value := range sources {
		if value == endpoint {
			cursor.source = id
		}
	}
	var total int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM internet_seen").Scan(&total); err != nil {
		return nil, err
	}
	if total > MaxMessages {
		return nil, ErrStore
	}
	if cursor.source == "" {
		cursor.done = true
		return cursor, nil
	}
	if err := tx.QueryRowContext(ctx, "SELECT coalesce(max(id),''),count(*) FROM internet_seen WHERE source=?", cursor.source).Scan(&cursor.high, &cursor.capacity); err != nil {
		return nil, err
	}
	if cursor.capacity > 0 && !canonicalEventID(cursor.high) {
		return nil, ErrStore
	}
	cursor.done = cursor.capacity == 0
	return cursor, nil
}

func (s *Service) nextInternetInventory(ctx context.Context, cursor *internetInventoryCursor) ([]InternetInventoryItem, error) {
	if cursor == nil || cursor.scope == nil {
		return nil, ErrStore
	}
	a, ctx, release, err := s.acquireFor(ctx, cursor.scope)
	if err != nil {
		return nil, err
	}
	defer release()
	if cursor.done {
		return nil, nil
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	// The first page includes empty/corrupt IDs so they cannot hide below a
	// synthetic empty lower bound. Later pages use the exact authenticated ID.
	query := "SELECT id,record FROM internet_seen WHERE source=? AND id<=? ORDER BY id LIMIT ?"
	args := []any{cursor.source, cursor.high, internetInventoryPageSize}
	if cursor.after != "" {
		query = "SELECT id,record FROM internet_seen WHERE source=? AND id>? AND id<=? ORDER BY id LIMIT ?"
		args = []any{cursor.source, cursor.after, cursor.high, internetInventoryPageSize}
	}
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	page := make([]InternetInventoryItem, 0, internetInventoryPageSize)
	last := cursor.after
	for rows.Next() {
		var id, encrypted string
		if err := rows.Scan(&id, &encrypted); err != nil {
			return nil, err
		}
		item, err := s.readInternetSeen(ctx, id, cursor.source, encrypted)
		if err != nil || id <= last || id > cursor.high || cursor.count+len(page) >= MaxMessages {
			return nil, ErrStore
		}
		page = append(page, item)
		last = id
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	cursor.count += len(page)
	cursor.after = last
	cursor.done = len(page) < internetInventoryPageSize || last == cursor.high
	return page, nil
}
