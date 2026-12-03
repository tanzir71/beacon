package addressbook

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestResourceSeedAuthoritySmoke(t *testing.T) {
	m, curator, _ := seedFixture(t)
	m.Version, m.Entries = 4, []SeedEntry{}
	m.Resources = []SeedResource{
		{Purpose: "runtime", Name: "php", Version: "8.3.33", OS: "windows", Arch: "amd64", URL: "https://downloads.example/php.zip", SHA256: strings.Repeat("a", 64), MaxBytes: 64 << 20, Redirects: []string{"https://mirror.example/php.zip"}},
		{Purpose: "updates", Name: "beacon", URL: "https://api.example/releases/latest", ReleasePrefix: "https://releases.example/beacon/tag/", MaxBytes: 64 << 10},
	}
	original := m.Resources[0].Redirects[0]
	wire, err := CreateSeedBundle(t.Context(), curator, m, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	if m.Resources[0].Redirects[0] != original {
		t.Fatal("signing mutated caller resources")
	}
	review, err := ReviewSeedBundle(wire, recordTime)
	if err != nil || !review.Valid || len(review.Resources) != 2 || len(review.Entries) != 0 || len(review.InternetEndpoints) != 0 {
		t.Fatal("resource review lost purpose or signature evidence", review, err)
	}
	var tampered SeedBundle
	if err := json.Unmarshal(wire, &tampered); err != nil {
		t.Fatal(err)
	}
	tampered.Manifest.Resources[0].SHA256 = strings.Repeat("b", 64)
	edited, _ := json.Marshal(tampered)
	if changed, err := ReviewSeedBundle(edited, recordTime); err != nil || changed.Valid || changed.Signers[0].Verified {
		t.Fatal("checksum edit retained SDK signature", changed, err)
	}
	owner := testIdentity(t)
	path := filepath.Join(t.TempDir(), "book.db")
	book, err := Open(t.Context(), path, owner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = book.Close() }()
	if routes, err := book.ResourceSeedRoutes(t.Context(), recordTime); err != nil || len(routes) != 0 {
		t.Fatal("unapproved resources became available", err)
	}
	if _, err := book.ImportSeedBundle(t.Context(), wire, strings.Repeat("f", 64), recordTime); !errors.Is(err, ErrSeedApproval) {
		t.Fatal("unreviewed resource import accepted", err)
	}
	if _, err := book.ImportSeedBundle(t.Context(), wire, review.Digest, recordTime); err != nil {
		t.Fatal(err)
	}
	for _, get := range []func() (int, error){
		func() (int, error) { routes, err := book.SeedRoutes(t.Context(), recordTime); return len(routes), err },
		func() (int, error) {
			routes, err := book.InternetSeedRoutes(t.Context(), recordTime)
			return len(routes), err
		},
	} {
		if count, err := get(); err != nil || count != 0 {
			t.Fatal("resource approval granted peer/relay authority", count, err)
		}
	}
	routes, err := book.ResourceSeedRoutes(t.Context(), recordTime)
	if err != nil || len(routes) != 2 {
		t.Fatal("approved resource routes missing", err)
	}
	for _, mutate := range []func(*ResourceSeedRoute){
		func(r *ResourceSeedRoute) { r.Resource.URL = "https://unapproved.example/php.zip" },
		func(r *ResourceSeedRoute) { r.Resource.Purpose = "updates" },
		func(r *ResourceSeedRoute) { r.Resource.SHA256 = strings.Repeat("c", 64) },
		func(r *ResourceSeedRoute) { r.Resource.MaxBytes++ },
		func(r *ResourceSeedRoute) { r.Resource.Redirects[0] = "https://unapproved.example/php.zip" },
		func(r *ResourceSeedRoute) { r.ExpiresAt++ },
	} {
		changed := routes[0]
		changed.Resource.Redirects = slices.Clone(changed.Resource.Redirects)
		mutate(&changed)
		if _, cancel, err := book.AuthorizeResourceSeedRoute(t.Context(), t.Context(), changed, recordTime); err == nil {
			cancel()
			t.Fatal("inspection fields widened signed resource authority")
		}
	}
	lease, cancel, err := book.AuthorizeResourceSeedRoute(t.Context(), t.Context(), routes[0], recordTime)
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()
	if _, err := book.SetSeedEnabled(t.Context(), review.Key, false, recordTime); err != nil {
		t.Fatal(err)
	}
	select {
	case <-lease.Done():
	case <-time.After(time.Second):
		t.Fatal("resource disable did not revoke its current lease")
	}
	if _, cancel, err := book.AuthorizeResourceSeedRoute(t.Context(), t.Context(), routes[0], recordTime); err == nil {
		cancel()
		t.Fatal("disabled resource retained authority")
	}
	if err := book.Close(); err != nil {
		t.Fatal(err)
	}
	if persisted, err := os.ReadFile(path); err != nil || bytes.Contains(persisted, []byte("downloads.example")) {
		t.Fatal("reviewed sources were not privately stored", err)
	}
	book, err = Open(t.Context(), path, owner)
	if err != nil {
		t.Fatal(err)
	}
	if routes, err := book.ResourceSeedRoutes(t.Context(), recordTime); err != nil || len(routes) != 0 {
		t.Fatal("restart forgot disabled state", err)
	}
	if _, err := book.SetSeedEnabled(t.Context(), review.Key, true, recordTime); err != nil {
		t.Fatal(err)
	}
	if routes, err := book.ResourceSeedRoutes(t.Context(), time.Unix(m.ExpiresAt, 0)); err != nil || len(routes) != 0 {
		t.Fatal("expired sources retained authority", err)
	}
}

func TestResourceSeedPurposeBoundarySmoke(t *testing.T) {
	m, curator, _ := seedFixture(t)
	m.Version, m.Entries = 4, []SeedEntry{}
	resource := SeedResource{Purpose: "runtime", Name: "php", Version: "8.3.33", OS: "windows", Arch: "amd64", URL: "https://downloads.example/php.zip", SHA256: strings.Repeat("a", 64), MaxBytes: 64 << 20}
	for _, mutate := range []func(*SeedManifest){
		func(m *SeedManifest) { m.Version = 2 },
		func(m *SeedManifest) { m.InternetEndpoints = []string{"wss://relay.example"} },
		func(m *SeedManifest) { m.Resources[0].Purpose = "relay" },
		func(m *SeedManifest) { m.Resources[0].URL = "http://downloads.example/php.zip" },
		func(m *SeedManifest) { m.Resources[0].URL = "https://user:secret@downloads.example/php.zip" },
		func(m *SeedManifest) { m.Resources[0].URL = "https://downloads.example/php.zip?secret=token" },
		func(m *SeedManifest) {
			m.Resources[0].Redirects = []string{"https://other.example/file", "https://other.example/file"}
		},
		func(m *SeedManifest) { m.Resources[0].SHA256 = "" },
		func(m *SeedManifest) { m.Resources[0].MaxBytes = 0 },
		func(m *SeedManifest) { m.Resources[0].ReleasePrefix = "https://releases.example/tag/" },
		func(m *SeedManifest) { m.Resources = append(m.Resources, m.Resources[0]) },
	} {
		changed := m
		changed.Resources = []SeedResource{resource}
		mutate(&changed)
		if _, err := CreateSeedBundle(t.Context(), curator, changed, recordTime); err == nil {
			t.Fatal("confused or unbounded resource was signed", changed.Resources)
		}
	}
}
