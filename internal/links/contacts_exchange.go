package links

import (
	"context"
	"time"
)

// Import accepts a verified warm record without creating a saved contact or
// human verification. The current transport policy still governs any later dial.
func (s *ContactsService) Import(ctx context.Context, wire []byte, now time.Time) (bool, error) {
	book, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	changed, err := book.Import(ctx, wire, now)
	if err == nil && changed {
		s.routingChanged()
	}
	return changed, err
}

// PublishLocal owns persisted monotonic self-publication without network I/O.
func (s *ContactsService) PublishLocal(ctx context.Context, addresses []string, now time.Time) ([]byte, bool, error) {
	return s.PublishLocalRoles(ctx, addresses, nil, now)
}

// PublishLocalRoles binds role publication to the current Contacts invocation.
func (s *ContactsService) PublishLocalRoles(ctx context.Context, addresses, roles []string, now time.Time) ([]byte, bool, error) {
	book, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, false, err
	}
	defer release()
	return book.PublishLocalRoles(ctx, addresses, roles, now)
}

// ExchangePage supplies signed public records only, bounded before decryption.
func (s *ContactsService) ExchangePage(ctx context.Context, cursor, limit int) ([][]byte, int, error) {
	book, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, 0, err
	}
	defer release()
	return book.ExchangePage(ctx, cursor, limit)
}
