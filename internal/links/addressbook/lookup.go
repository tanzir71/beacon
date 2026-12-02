package addressbook

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"
)

// Record reads and verifies one current subject-signed row without enumerating
// the directory. A missing row returns nil; invalid, expired or corrupt authority
// is refused. Returned canonical bytes are independent of the encrypted store.
func (b *Book) Record(ctx context.Context, public string, now time.Time) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key, err := hex.DecodeString(public)
	if err != nil || len(key) != 32 || hex.EncodeToString(key) != public {
		return nil, ErrRecord
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return nil, ErrClosed
	}
	var encrypted string
	err = b.db.QueryRowContext(ctx, "SELECT payload FROM records WHERE public_key=?", public).Scan(&encrypted)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, storeError(err)
	}
	record, err := b.decrypt(ctx, public, encrypted)
	if err != nil {
		return nil, err
	}
	if err := validAt(record.record, now); err != nil {
		return nil, err
	}
	return record.wire, nil
}
