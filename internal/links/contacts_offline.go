package links

import (
	"context"
	"time"

	"github.com/tanzir71/beacon/internal/links/addressbook"
)

// ExportOffline snapshots private signed-record/contact choices within the
// current Links owner. The caller must use passphrase-encrypted bundle export.
func (s *ContactsService) ExportOffline(ctx context.Context) ([]byte, error) {
	book, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return book.ExportOffline(ctx)
}

// MergeOffline commits a verified offline address book, preserving existing
// local names/trust/preferences and never dialing. Routing sees only committed
// changes; live policy and signed-record expiry still govern every later dial.
func (s *ContactsService) MergeOffline(ctx context.Context, wire []byte, now time.Time) (addressbook.OfflineMergeResult, error) {
	book, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return addressbook.OfflineMergeResult{}, err
	}
	defer release()
	result, err := book.MergeOffline(ctx, wire, now)
	if err == nil && (result.Records > 0 || result.Contacts > 0) {
		s.routingChanged()
	}
	return result, err
}
