package links

import (
	"context"
	"time"

	"github.com/tanzir71/beacon/internal/links/addressbook"
)

// AllowIncoming remembers a validated contact action in this app session. The
// current book, authenticated peer identity and path policy still gate every
// incoming connection. Starting a new app does not restore this permission.
func (s *ContactsService) AllowIncoming(public string) {
	s.mu.Lock()
	if s.incoming == nil {
		s.incoming = make(map[string]bool)
	}
	if len(s.incoming) < addressbook.MaxRecords || s.incoming[public] {
		s.incoming[public] = true
	}
	s.mu.Unlock()
	s.routingChanged()
}

// IncomingAllowed reads only current-session choices, without opening the book.
func (s *ContactsService) IncomingAllowed(public string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.incoming[public]
}

// AuthorizePeerRecordFor binds an incoming source to this exact Contacts Run.
func (s *ContactsService) AuthorizePeerRecordFor(ctx, lifetime context.Context, wire []byte, now time.Time) (context.Context, context.CancelFunc, error) {
	return s.internetLease(ctx, lifetime, func(book *addressbook.Book, op, parent context.Context) (context.Context, context.CancelFunc, error) {
		return book.AuthorizePeerRecordFor(op, parent, wire, now)
	})
}
