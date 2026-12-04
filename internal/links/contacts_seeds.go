package links

import (
	"context"
	"time"

	"github.com/tanzir71/beacon/internal/links/addressbook"
)

// SignSeedBundle uses this installation's SDK identity without exporting a key.
// It does not approve or import the resulting public bundle.
func (s *ContactsService) SignSeedBundle(ctx context.Context, wire []byte, cosign bool, now time.Time) ([]byte, error) {
	_, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	if cosign {
		return addressbook.CosignSeedBundle(ctx, s.id, wire, now)
	}
	return addressbook.SignSeedManifest(ctx, s.id, wire, now)
}

// SeedUpdates is a separate bounded hint so record routing cannot consume it.
func (s *ContactsService) SeedUpdates() <-chan struct{} { return s.seedChanges }

// InternetSeedUpdates has a separate consumer from LAN seed routing.
func (s *ContactsService) InternetSeedUpdates() <-chan struct{} { return s.internetChanges }

// ResourceSeedUpdates has one bounded consumer: the already opt-in root update
// monitor. Store readiness and reviewed update-source edits are local hints.
func (s *ContactsService) ResourceSeedUpdates() <-chan struct{} { return s.resourceChanges }

func (s *ContactsService) resourceSeedsChanged() {
	select {
	case s.resourceChanges <- struct{}{}:
	default:
	}
}

func (s *ContactsService) notifyResourceSources(resources []addressbook.SeedResource) {
	for _, resource := range resources {
		if resource.Purpose == "updates" {
			s.resourceSeedsChanged()
			return
		}
	}
}

func (s *ContactsService) seedsChanged() {
	select {
	case s.internetChanges <- struct{}{}:
	default:
	}
	select {
	case s.seedChanges <- struct{}{}:
	default:
	}
}

// InternetRetryAt observes the current book's schedule without reserving I/O.
func (s *ContactsService) InternetRetryAt(ctx context.Context, route addressbook.InternetSeedRoute, now time.Time) (time.Time, error) {
	book, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return time.Time{}, err
	}
	defer release()
	return book.InternetRetryAt(ctx, route, now)
}

// SeedBundles lists local approvals without requiring an active transport.
func (s *ContactsService) SeedBundles(ctx context.Context, now time.Time) ([]addressbook.SeedSummary, error) {
	book, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return book.SeedBundles(ctx, now)
}

// ImportSeedBundle approves only the exact review digest with every proof valid.
func (s *ContactsService) ImportSeedBundle(ctx context.Context, wire []byte, digest string, now time.Time) (addressbook.SeedSummary, error) {
	book, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return addressbook.SeedSummary{}, err
	}
	defer release()
	result, err := book.ImportSeedBundle(ctx, wire, digest, now)
	if err == nil {
		s.seedsChanged()
		s.notifyResourceSources(result.Resources)
	}
	return result, err
}

// SetSeedEnabled changes local introduction authority, never contact trust.
func (s *ContactsService) SetSeedEnabled(ctx context.Context, key string, enabled bool, now time.Time) (addressbook.SeedSummary, error) {
	book, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return addressbook.SeedSummary{}, err
	}
	defer release()
	result, err := book.SetSeedEnabled(ctx, key, enabled, now)
	if err == nil {
		s.seedsChanged()
		s.notifyResourceSources(result.Resources)
	}
	return result, err
}

// ExportSeedBundle returns signed public list bytes, never local approval state.
func (s *ContactsService) ExportSeedBundle(ctx context.Context, key string) ([]byte, error) {
	book, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return book.ExportSeedBundle(ctx, key)
}

// SeedRoutes provides only currently enabled introductions for the owned router.
func (s *ContactsService) SeedRoutes(ctx context.Context, now time.Time) ([]addressbook.SeedRoute, error) {
	book, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return book.SeedRoutes(ctx, now)
}

// InternetSeedRoutes supplies approved endpoint introductions, without enabling
// a backend or bypassing the transport's policy and traffic admission.
func (s *ContactsService) InternetSeedRoutes(ctx context.Context, now time.Time) ([]addressbook.InternetSeedRoute, error) {
	book, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return book.InternetSeedRoutes(ctx, now)
}

// AuthorizeInternetSeedRoute is source validation only; no connection is opened.
// Link the returned lease to the caller, not this short operation's context.
func (s *ContactsService) AuthorizeInternetSeedRoute(ctx context.Context, route addressbook.InternetSeedRoute, now time.Time) (context.Context, context.CancelFunc, error) {
	return s.AuthorizeInternetSeedRouteFor(ctx, ctx, route, now)
}

// ReserveSeedDial commits its shared retry step before any transport wait.
func (s *ContactsService) ReserveSeedDial(ctx context.Context, route addressbook.SeedRoute, now time.Time) (*addressbook.DialReservation, error) {
	book, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return book.ReserveSeedDial(ctx, route, now)
}
