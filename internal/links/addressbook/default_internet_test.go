package addressbook

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestBundledInternetSeedStartupSmoke(t *testing.T) {
	m, curator, _ := seedFixture(t)
	m.Version, m.ID, m.Entries = 2, "beacon-default-internet", []SeedEntry{}
	m.InternetEndpoints = []string{"wss://a.example", "wss://b.example", "wss://c.example"}
	wire, err := CreateSeedBundle(t.Context(), curator, m, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	document, _ := json.Marshal(struct {
		Version int             `json:"version"`
		Signers []string        `json:"signers"`
		Bundle  json.RawMessage `json:"bundle"`
	}{1, []string{curator.NostrPublicKey().Hex()}, wire})
	loaded, review, err := ReviewBundledInternetSeeds(document, recordTime)
	if err != nil || !review.Valid || !bytes.Equal(loaded, wire) {
		t.Fatal("compiled proof", err)
	}
	if _, expired, err := ReviewBundledInternetSeeds(document, time.Unix(m.ExpiresAt, 0)); err != nil || !expired.Expired || expired.Valid {
		t.Fatal("expired material lost review", err)
	}
	bad := bytes.Replace(document, []byte(curator.NostrPublicKey().Hex()), []byte(testIdentity(t).NostrPublicKey().Hex()), 1)
	if _, _, err := ReviewBundledInternetSeeds(bad, recordTime); err == nil {
		t.Fatal("unmatched publisher pin accepted")
	}
	if empty, _, err := ReviewBundledInternetSeeds([]byte(`{"version":1,"signers":[],"bundle":null}`), recordTime); err != nil || empty != nil {
		t.Fatal("placeholder granted authority", err)
	}
	book, err := Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), testIdentity(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = book.Close() }()
	if err := book.InstallBundledInternetSeeds(t.Context(), loaded, recordTime); err != nil {
		t.Fatal(err)
	}
	if _, err := book.SetSeedEnabled(t.Context(), review.Key, false, recordTime); err != nil {
		t.Fatal(err)
	}
	if err := book.InstallBundledInternetSeeds(t.Context(), loaded, recordTime); err != nil {
		t.Fatal(err)
	}
	m.IssuedAt++
	newer, err := CreateSeedBundle(t.Context(), curator, m, recordTime.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if err := book.InstallBundledInternetSeeds(t.Context(), newer, recordTime.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := book.InstallBundledInternetSeeds(t.Context(), loaded, recordTime.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	lists, err := book.SeedBundles(t.Context(), recordTime.Add(time.Second))
	if err != nil || len(lists) != 1 || lists[0].Enabled || lists[0].IssuedAt != m.IssuedAt {
		t.Fatal("startup changed disable/high-water", lists, err)
	}
	other, err := Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), testIdentity(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = other.Close() }()
	m.ID = "owner-choice"
	choice, err := CreateSeedBundle(t.Context(), curator, m, recordTime.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	choiceReview, _ := ReviewSeedBundle(choice, recordTime.Add(time.Second))
	if _, err := other.ImportSeedBundle(t.Context(), choice, choiceReview.Digest, recordTime.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := other.SetSeedEnabled(t.Context(), choiceReview.Key, false, recordTime.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := other.InstallBundledInternetSeeds(t.Context(), loaded, recordTime.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	lists, err = other.SeedBundles(t.Context(), recordTime.Add(time.Second))
	if err != nil || len(lists) != 1 || lists[0].Key != choiceReview.Key || lists[0].Enabled {
		t.Fatal("overwrote owner choice", lists, err)
	}
}

func TestInternetSeedOwnerReplacementSmoke(t *testing.T) {
	m, curator, _ := seedFixture(t)
	m.Version, m.Entries = 2, []SeedEntry{}
	m.InternetEndpoints = []string{"wss://a.example", "wss://b.example", "wss://c.example"}
	wire, err := CreateSeedBundle(t.Context(), curator, m, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	source, _ := ReviewSeedBundle(wire, recordTime)
	owner := testIdentity(t)
	book, err := Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), owner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = book.Close() }()
	if _, err := book.ImportSeedBundle(t.Context(), wire, source.Digest, recordTime); err != nil {
		t.Fatal(err)
	}
	routes, err := book.InternetSeedRoutes(t.Context(), recordTime)
	if err != nil || len(routes) != 3 {
		t.Fatal(err)
	}
	reservation, err := book.ReserveInternetDial(t.Context(), routes[0], recordTime)
	if err != nil || !reservation.Granted() {
		t.Fatal("initial retry reservation", err)
	}
	edited, err := EditInternetSeedBundle(t.Context(), owner, wire, []string{routes[0].URL, "wss://edited.example"}, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	review, _ := ReviewSeedBundle(edited, recordTime)
	if len(review.Signers) != 1 || review.Signers[0].PublicKey != owner.NostrPublicKey().Hex() || review.Key == source.Key {
		t.Fatal("edited list attributed to curator")
	}
	if _, err := book.ReplaceInternetSeedBundle(t.Context(), edited, review.Digest, source.Key, review.Digest, nil, recordTime); !errors.Is(err, ErrSeedApproval) {
		t.Fatal("stale source accepted", err)
	}
	if !routes[0].ApprovalCurrent(recordTime) {
		t.Fatal("failed edit revoked source")
	}
	if _, err := book.ReplaceInternetSeedBundle(t.Context(), edited, review.Digest, source.Key, source.Digest, nil, recordTime); err != nil {
		t.Fatal(err)
	}
	if routes[0].ApprovalCurrent(recordTime) {
		t.Fatal("old source authority survived replacement")
	}
	lists, err := book.SeedBundles(t.Context(), recordTime)
	if err != nil || len(lists) != 2 {
		t.Fatal(lists, err)
	}
	for _, list := range lists {
		if list.Enabled != (list.Key == review.Key) {
			t.Fatal("non-atomic replacement", lists)
		}
	}
	current, err := book.InternetSeedRoutes(t.Context(), recordTime)
	if err != nil || len(current) != 2 {
		t.Fatal("replacement routes", err)
	}
	for _, route := range current {
		if route.URL == routes[0].URL {
			if retry, err := book.ReserveInternetDial(t.Context(), route, recordTime); err != nil || retry.Granted() {
				t.Fatal("editing reset shared endpoint backoff", err)
			}
		}
	}
	renewed, err := EditInternetSeedBundle(t.Context(), owner, edited, []string{"wss://again.example"}, recordTime.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	renewal, _ := ReviewSeedBundle(renewed, recordTime.Add(time.Second))
	if renewal.Key != review.Key {
		t.Fatal("repeat edits consumed new identities")
	}
	if _, err := book.ReplaceInternetSeedBundle(t.Context(), renewed, renewal.Digest, review.Key, review.Digest, nil, recordTime.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
}
