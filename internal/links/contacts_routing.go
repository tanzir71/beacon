package links

import (
	"context"
	"time"

	"github.com/tanzir71/beacon/internal/links/addressbook"
)

// RoutingUpdates is a bounded hint; persisted state remains authoritative.
func (s *ContactsService) RoutingUpdates() <-chan struct{} { return s.changes }

func (s *ContactsService) routingChanged() {
	select {
	case s.changes <- struct{}{}:
	default:
	}
}

// Records supplies canonical current signed introductions to the policy router.
// Human trust is not imported; the transport still refuses off-link addresses.
func (s *ContactsService) Records(ctx context.Context, now time.Time) ([][]byte, error) {
	book, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return book.Records(ctx, now)
}

// ReserveDial owns the short SQLite operation, never the ensuing network wait.
func (s *ContactsService) ReserveDial(ctx context.Context, wire []byte, now time.Time) (*addressbook.DialReservation, error) {
	book, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return book.ReserveDial(ctx, wire, now)
}

// DialSucceeded records only the current attempt's successful Beacon handshake.
func (s *ContactsService) DialSucceeded(ctx context.Context, reservation *addressbook.DialReservation) error {
	book, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	return book.DialSucceeded(ctx, reservation)
}
