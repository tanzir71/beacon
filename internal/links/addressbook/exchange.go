package addressbook

import (
	"context"

	"github.com/tanzir71/beacon/internal/links/policy"
)

// ExchangePage reads only one bounded page, retaining row positions even for
// expired entries. The sender must check current validity before disclosure.
// It returns signed bytes only, never contacts or retry/private-name metadata.
func (b *Book) ExchangePage(ctx context.Context, cursor, limit int) ([][]byte, int, error) {
	if cursor < 0 || cursor > MaxRecords || limit < 0 || limit > policy.Exchange().RecordsPerFrame {
		return nil, 0, ErrRecord
	}
	if limit == 0 {
		return nil, cursor, nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return nil, 0, ErrClosed
	}
	rows, err := b.db.QueryContext(ctx, "SELECT public_key,payload FROM records ORDER BY public_key LIMIT ? OFFSET ?", limit, cursor)
	if err != nil {
		return nil, 0, storeError(err)
	}
	defer func() { _ = rows.Close() }()
	var result [][]byte
	for rows.Next() {
		var public, payload string
		if err := rows.Scan(&public, &payload); err != nil {
			return nil, 0, storeError(err)
		}
		v, err := b.decrypt(ctx, public, payload)
		if err != nil {
			return nil, 0, err
		}
		result = append(result, v.wire)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, storeError(err)
	}
	next := cursor + len(result)
	if len(result) < limit || next >= MaxRecords {
		next = 0
	}
	return result, next, nil
}
