package links

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/addressbook"
)

func TestExpiredBundledInternetListRemainsEditableWithoutStartupAuthority(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	curator, owner := testIdentity(t), testIdentity(t)
	m := addressbook.SeedManifest{Version: 2, ID: "beacon-default-internet", Name: "Default review", IssuedAt: now.Add(-2 * time.Hour).Unix(), ExpiresAt: now.Add(-time.Hour).Unix(), Entries: []addressbook.SeedEntry{}, InternetEndpoints: []string{"wss://a.example", "wss://b.example", "wss://c.example"}}
	wire, err := addressbook.CreateSeedBundle(t.Context(), curator, m, time.Unix(m.IssuedAt, 0))
	if err != nil {
		t.Fatal(err)
	}
	document, _ := json.Marshal(struct {
		Version int             `json:"version"`
		Signers []string        `json:"signers"`
		Bundle  json.RawMessage `json:"bundle"`
	}{1, []string{curator.NostrPublicKey().Hex()}, wire})
	s := NewContactsService(owner, filepath.Join(t.TempDir(), "contacts.db"), WithBundledInternetSeeds(document))
	if s.Ready() {
		t.Fatal("constructor acquired store authority")
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	deadline := time.Now().Add(3 * time.Second)
	for !s.Ready() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	lists, err := s.SeedBundles(t.Context(), now)
	if err != nil || len(lists) != 1 || !lists[0].Included || lists[0].Installed || !lists[0].Expired {
		t.Fatal("expired default disrupted local owner or disappeared", lists, err)
	}
	routes, err := s.InternetSeedRoutes(t.Context(), now)
	if err != nil || len(routes) != 0 {
		t.Fatal("expired default granted a route", routes, err)
	}
	source := lists[0]
	edited, err := s.EditInternetSeedBundle(t.Context(), source.Key, source.Digest, []string{"wss://owner.example"}, now)
	if err != nil {
		t.Fatal(err)
	}
	review, err := addressbook.ReviewSeedBundle(edited, now)
	if err != nil || !review.Valid {
		t.Fatal(err)
	}
	routes, err = s.InternetSeedRoutes(t.Context(), now)
	if err != nil || len(routes) != 0 {
		t.Fatal("preparation granted a route", err)
	}
	if _, err := s.ReplaceInternetSeedBundle(t.Context(), edited, review.Digest, source.Key, source.Digest, now); err != nil {
		t.Fatal(err)
	}
	routes, err = s.InternetSeedRoutes(t.Context(), now)
	if err != nil || len(routes) != 1 || routes[0].URL != "wss://owner.example" {
		t.Fatal("reviewed owner replacement missing", routes, err)
	}
}
