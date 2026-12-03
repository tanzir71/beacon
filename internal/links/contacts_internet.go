package links

import (
	"context"
	"net/netip"
	"time"

	"github.com/tanzir71/beacon/internal/links/addressbook"
)

func (s *ContactsService) ResourceSeedRoutes(ctx context.Context, now time.Time) ([]addressbook.ResourceSeedRoute, error) {
	book, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return book.ResourceSeedRoutes(ctx, now)
}

func (s *ContactsService) ResourceInternetRoute(ctx context.Context, route addressbook.ResourceSeedRoute, destination string, now time.Time) (addressbook.InternetSeedRoute, error) {
	book, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return addressbook.InternetSeedRoute{}, err
	}
	defer release()
	return book.ResourceInternetRoute(ctx, route, destination, now)
}

func (s *ContactsService) AuthorizeResourceSeedRoute(ctx, lifetime context.Context, route addressbook.ResourceSeedRoute, now time.Time) (context.Context, context.CancelFunc, error) {
	return s.internetLease(ctx, lifetime, func(book *addressbook.Book, op, parent context.Context) (context.Context, context.CancelFunc, error) {
		return book.AuthorizeResourceSeedRoute(op, parent, route, now)
	})
}

// internetLease uses the current store invocation for BOTH operation and lifetime
// cancellation, while releasing the bounded operation slot immediately afterward.
func (s *ContactsService) internetLease(ctx, lifetime context.Context, run func(*addressbook.Book, context.Context, context.Context) (context.Context, context.CancelFunc, error)) (context.Context, context.CancelFunc, error) {
	a, opCtx, release, err := s.acquireScope(ctx)
	if err != nil {
		return nil, nil, err
	}
	defer release()
	parent, cancelParent := context.WithCancel(lifetime)
	stop := context.AfterFunc(a.ctx, cancelParent)
	lease, cancel, err := run(a.book, opCtx, parent)
	if err != nil {
		stop()
		cancelParent()
		return nil, nil, err
	}
	return lease, func() { stop(); cancelParent(); cancel() }, nil
}

// AuthorizeInternetSeedRouteFor separates operation and source lifetime while
// keeping both revocable by this exact Contacts Run.
func (s *ContactsService) AuthorizeInternetSeedRouteFor(ctx, lifetime context.Context, route addressbook.InternetSeedRoute, now time.Time) (context.Context, context.CancelFunc, error) {
	return s.internetLease(ctx, lifetime, func(book *addressbook.Book, op, parent context.Context) (context.Context, context.CancelFunc, error) {
		return book.AuthorizeInternetSeedRouteFor(op, parent, route, now)
	})
}

// ReserveInternetDial commits durable retry before any resolution or socket.
func (s *ContactsService) ReserveInternetDial(ctx context.Context, route addressbook.InternetSeedRoute, now time.Time) (*addressbook.InternetReservation, error) {
	book, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return book.ReserveInternetDial(ctx, route, now)
}

// AuthorizeInternetDNSFor checks the exact source, hostname and retry quota at a
// resolver socket boundary and charges its configured destination durably.
func (s *ContactsService) AuthorizeInternetDNSFor(ctx, lifetime context.Context, reservation *addressbook.InternetReservation, hostname, network string, server netip.AddrPort, now time.Time) (context.Context, context.CancelFunc, error) {
	return s.internetLease(ctx, lifetime, func(book *addressbook.Book, op, parent context.Context) (context.Context, context.CancelFunc, error) {
		return book.AuthorizeInternetDNSFor(op, parent, reservation, hostname, network, server, now)
	})
}

// GrantInternetDestination charges one IP for the current reserved attempt.
func (s *ContactsService) GrantInternetDestination(ctx context.Context, reservation *addressbook.InternetReservation, address netip.Addr, now time.Time) (*addressbook.InternetPermit, error) {
	book, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return book.GrantInternetDestination(ctx, reservation, address, now)
}

// ConsumeInternetPermitFor binds the exact endpoint/IP to a live connection
// lease without retaining a short database operation slot for that connection.
func (s *ContactsService) ConsumeInternetPermitFor(ctx, lifetime context.Context, permit *addressbook.InternetPermit, endpoint string, address netip.Addr, now time.Time) (context.Context, context.CancelFunc, error) {
	return s.internetLease(ctx, lifetime, func(book *addressbook.Book, op, parent context.Context) (context.Context, context.CancelFunc, error) {
		return book.ConsumeInternetPermitFor(op, parent, permit, endpoint, address, now)
	})
}

// InternetDialSucceeded records a successful, current transport attempt.
func (s *ContactsService) InternetDialSucceeded(ctx context.Context, reservation *addressbook.InternetReservation, now time.Time) error {
	book, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	return book.InternetDialSucceeded(ctx, reservation, now)
}
