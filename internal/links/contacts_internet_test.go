package links

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/internet"
)

var _ internet.Sources = (*ContactsService)(nil)

func TestInternetLeaseStopsWithContactsRunBeforePendingOperationsJoin(t *testing.T) {
	id := testIdentity(t)
	service := NewContactsService(id, filepath.Join(t.TempDir(), "book.db"))
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- service.Run(ctx) }()
	defer stop()
	deadline := time.Now().Add(3 * time.Second)
	for !service.Ready() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !service.Ready() {
		t.Fatal("contacts not ready")
	}
	now := time.Now()
	manifest := addressbook.SeedManifest{Version: 2, ID: "lease-test", Name: "Local fixture", IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix(), Entries: []addressbook.SeedEntry{}, InternetEndpoints: []string{"wss://approved.example/inbox"}}
	wire, err := addressbook.CreateSeedBundle(t.Context(), id, manifest, now)
	if err != nil {
		t.Fatal(err)
	}
	review, err := addressbook.ReviewSeedBundle(wire, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ImportSeedBundle(t.Context(), wire, review.Digest, now); err != nil {
		t.Fatal(err)
	}
	routes, err := service.InternetSeedRoutes(t.Context(), now)
	if err != nil || len(routes) != 1 {
		t.Fatal("route unavailable", err)
	}
	op, cancelOp := context.WithCancel(t.Context())
	lease, cancel, err := service.AuthorizeInternetSeedRouteFor(op, t.Context(), routes[0], now)
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()
	cancelOp()
	if lease.Err() != nil {
		t.Fatal("operation release cancelled long source lifetime")
	}
	_, pending, release, err := service.acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	stop()
	select {
	case <-lease.Done():
	case <-time.After(time.Second):
		release()
		t.Fatal("source lifetime waited for pending operations")
	}
	select {
	case <-pending.Done():
	case <-time.After(time.Second):
		release()
		t.Fatal("operation not cancelled on Run stop")
	}
	select {
	case result := <-done:
		release()
		t.Fatal("Run failed to join a pending operation", result)
	default:
	}
	release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, cancel, err := service.AuthorizeInternetSeedRoute(t.Context(), routes[0], now); err == nil {
		cancel()
		t.Fatal("stopped invocation revived source")
	}
}
