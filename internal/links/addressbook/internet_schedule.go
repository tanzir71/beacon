package addressbook

import (
	"context"
	"time"
)

// InternetRetryAt observes the durable origin schedule without spending a dial
// plan, advancing its clock or changing approval. It grants no network authority.
func (b *Book) InternetRetryAt(ctx context.Context, route InternetSeedRoute, now time.Time) (time.Time, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return time.Time{}, ErrClosed
	}
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return time.Time{}, storeError(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := b.internetRouteTx(ctx, tx, route, now); err != nil {
		return time.Time{}, err
	}
	state, err := b.readInternetRetry(ctx, tx, route.URL)
	if err != nil {
		return time.Time{}, err
	}
	if state.NextAttempt == 0 {
		return time.Time{}, nil
	}
	return time.UnixMilli(state.NextAttempt), nil
}
