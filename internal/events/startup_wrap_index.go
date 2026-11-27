package events

import (
	"context"
	"database/sql"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/i18n"
)

// Startup alone owns this transaction-bound index. Both maps are bounded by
// MaxMessages. Every packet still passes canonical ID, recipient and signature
// validation; the Service may reuse an exact previously SDK-verified fact.
type startupWrapIndex struct {
	wraps      map[string]string
	recipients map[string]nostr.PubKey
	statement  *sql.Stmt
}

func newStartupWrapIndex(ctx context.Context, tx *sql.Tx) (*startupWrapIndex, error) {
	rows, err := tx.QueryContext(ctx, "SELECT id,rumor FROM giftwraps LIMIT ?", MaxMessages+1)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	index := &startupWrapIndex{wraps: make(map[string]string), recipients: make(map[string]nostr.PubKey)}
	for rows.Next() {
		var id, rumor string
		if err := rows.Scan(&id, &rumor); err != nil {
			return nil, err
		}
		if len(index.wraps) >= MaxMessages {
			return nil, ErrStore
		}
		index.wraps[id] = rumor
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	index.statement, err = tx.PrepareContext(ctx, "INSERT INTO giftwraps(id,rumor,recipient,created,author,payload) VALUES(?,?,?,?,?,?)")
	if err != nil {
		return nil, err
	}
	return index, nil
}

func (i *startupWrapIndex) close() { _ = i.statement.Close() }

func (i *startupWrapIndex) insert(ctx context.Context, s *Service, rumor, recipient string, payload []byte, signature func(nostr.Event) bool) error {
	pub, exists := i.recipients[recipient]
	if !exists {
		var err error
		pub, err = nostr.PubKeyFromHex(recipient)
		if err != nil || len(i.recipients) >= MaxMessages {
			return ErrStore
		}
		i.recipients[recipient] = pub
	}
	event, err := s.storedWrap(pub, payload, signature)
	if err != nil {
		return err
	}
	id := event.ID.Hex()
	if existing, exists := i.wraps[id]; exists {
		if existing != rumor {
			return ErrStore
		}
		return nil
	}
	if len(i.wraps) >= MaxMessages {
		return i18n.Errorf("message.errorTheEncryptedEventStoreIsFullFreeSpaceBeforeImportingMoreMessages")
	}
	if _, err := i.statement.ExecContext(ctx, id, rumor, recipient, int64(event.CreatedAt), event.PubKey.Hex(), payload); err != nil {
		return err
	}
	i.wraps[id] = rumor
	return nil
}
