package main

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/addressbook"
)

func TestSeedOwnerEditOperatorAPISmoke(t *testing.T) {
	app := startPathApplication(t)
	api, err := newLocalAPI(app.State)
	if err != nil {
		t.Fatal(err)
	}
	waitSeedApplication(t, api)
	curator, err := identity.Open(filepath.Join(t.TempDir(), "curator.key"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	m := addressbook.SeedManifest{Version: 2, ID: "edit-smoke", Name: "Relay edit", IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix(), Entries: []addressbook.SeedEntry{}, InternetEndpoints: []string{"wss://before.example"}}
	wire, err := addressbook.CreateSeedBundle(t.Context(), curator, m, now)
	if err != nil {
		t.Fatal(err)
	}
	source, _ := addressbook.ReviewSeedBundle(wire, now)
	code, body := seedApplicationRequest(t, api, http.MethodPost, "/import", map[string]any{"bundle": json.RawMessage(wire), "digest": source.Digest, "confirmed": true}, true)
	if code != 200 {
		t.Fatal(code, string(body))
	}
	payload := map[string]any{"key": source.Key, "digest": source.Digest, "endpoints": []string{"wss://after.example"}}
	if code, _ := seedApplicationRequest(t, api, http.MethodPost, "/edit", payload, false); code != 403 {
		t.Fatal("edit bypassed CSRF", code)
	}
	code, body = seedApplicationRequest(t, api, http.MethodPost, "/edit", payload, true)
	if code != 200 {
		t.Fatal(code, string(body))
	}
	review, err := addressbook.ReviewSeedBundle(body, time.Now())
	if err != nil || !review.Valid || len(review.Signers) != 1 || review.Signers[0].PublicKey == curator.NostrPublicKey().Hex() {
		t.Fatal("incorrect edited signature", review, err)
	}
	edited := json.RawMessage(body)
	payload = map[string]any{"bundle": edited, "digest": review.Digest, "replaces": source.Key, "replaces_digest": source.Digest}
	if code, _ := seedApplicationRequest(t, api, http.MethodPost, "/import", payload, true); code != 400 {
		t.Fatal("edit activated without confirmation", code)
	}
	payload["confirmed"] = true
	code, body = seedApplicationRequest(t, api, http.MethodPost, "/import", payload, true)
	if code != 200 {
		t.Fatal(code, string(body))
	}
	code, body = seedApplicationRequest(t, api, http.MethodGet, "", nil, false)
	var listed struct {
		Lists []addressbook.SeedSummary `json:"lists"`
	}
	if code != 200 || json.Unmarshal(body, &listed) != nil {
		t.Fatal(code, string(body))
	}
	listed.Lists = explicitFixtureSeeds(t, listed.Lists)
	if len(listed.Lists) != 2 {
		t.Fatal("unexpected explicit lists", listed.Lists)
	}
	for _, list := range listed.Lists {
		if !list.Installed || list.Enabled != (list.Key == review.Key) {
			t.Fatal("operator replacement was not atomic", listed.Lists)
		}
	}
}
