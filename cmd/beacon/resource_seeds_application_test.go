package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/addressbook"
)

func TestResourceSeedOperatorReviewSmoke(t *testing.T) {
	app := startPathApplication(t)
	api, err := newLocalAPI(app.State)
	if err != nil {
		t.Fatal(err)
	}
	defer api.client.CloseIdleConnections()
	waitSeedApplication(t, api)
	manifest := seedApplicationManifest(t)
	manifest.Version, manifest.Entries = 4, []addressbook.SeedEntry{}
	manifest.Resources = []addressbook.SeedResource{{Purpose: "runtime", Name: "php", Version: "8.3.33", OS: "windows", Arch: "amd64", URL: "https://downloads.example/php.zip", SHA256: strings.Repeat("a", 64), MaxBytes: 64 << 20}}
	code, wire := seedApplicationRequest(t, api, http.MethodPost, "/sign", map[string]any{"manifest": manifest}, true)
	if code != http.StatusOK {
		t.Fatal("resource manifest signing", code, string(wire))
	}
	code, raw := seedApplicationRequest(t, api, http.MethodPost, "/review", map[string]any{"bundle": json.RawMessage(wire)}, true)
	var review addressbook.SeedReview
	if code != http.StatusOK || json.Unmarshal(raw, &review) != nil || !review.Valid || len(review.Signers) != 1 || !review.Signers[0].Verified || len(review.Resources) != 1 || review.Resources[0].SHA256 != manifest.Resources[0].SHA256 {
		t.Fatal("resource review omitted proof or artifact", code, string(raw))
	}
	if code, raw := seedApplicationRequest(t, api, http.MethodPost, "/import", map[string]any{"bundle": json.RawMessage(wire), "digest": review.Digest, "confirmed": false}, true); code != http.StatusBadRequest {
		t.Fatal("unconfirmed source imported", code, string(raw))
	}
	code, raw = seedApplicationRequest(t, api, http.MethodPost, "/import", map[string]any{"bundle": json.RawMessage(wire), "digest": review.Digest, "confirmed": true}, true)
	var imported addressbook.SeedSummary
	if code != http.StatusOK || json.Unmarshal(raw, &imported) != nil || !imported.Enabled || len(imported.Resources) != 1 || imported.Digest != review.Digest {
		t.Fatal("exact reviewed source import failed", code, string(raw))
	}
	code, raw = seedApplicationRequest(t, api, http.MethodGet, "/export?key="+review.Key, nil, false)
	if code != http.StatusOK {
		t.Fatal("resource export", code, string(raw))
	}
	if exported, err := addressbook.ReviewSeedBundle(raw, time.Now()); err != nil || exported.Digest != review.Digest {
		t.Fatal("export changed signed source", err)
	}
	code, raw = seedApplicationRequest(t, api, http.MethodPost, "/enabled", map[string]any{"key": review.Key, "enabled": false}, true)
	if code != http.StatusOK || json.Unmarshal(raw, &imported) != nil || imported.Enabled {
		t.Fatal("operator could not disable source", code, string(raw))
	}
}
