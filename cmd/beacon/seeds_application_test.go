package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

func seedApplicationManifest(t *testing.T) addressbook.SeedManifest {
	t.Helper()
	target, err := identity.Open(filepath.Join(t.TempDir(), "target.key"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	return addressbook.SeedManifest{Version: 1, ID: "campus", Name: "Private <lighthouses>", IssuedAt: now.Unix(), ExpiresAt: now.Add(24 * time.Hour).Unix(), Entries: []addressbook.SeedEntry{{PublicKey: target.NostrPublicKey().Hex(), PeerID: target.PeerID().String(), Addresses: []string{"/ip4/127.0.0.1/tcp/1/p2p/" + target.PeerID().String()}, Roles: []string{"rendezvous"}}}}
}

func seedApplicationRequest(t *testing.T, api *localAPI, method, path string, payload any, csrf bool) (int, []byte) {
	t.Helper()
	var body []byte
	if payload != nil {
		var err error
		body, err = json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
	}
	request, err := http.NewRequestWithContext(t.Context(), method, api.baseURL+"/_beacon/api/network/seeds"+path, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	if csrf {
		var status struct {
			Token string `json:"csrf_token"`
		}
		if err := api.get(t.Context(), "/_beacon/api/status", &status); err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Origin", api.baseURL)
		request.Header.Set("X-Beacon-CSRF", status.Token)
	}
	response, err := api.client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(response.Body, maximumCLIResponse+1))
	if err != nil || len(data) > maximumCLIResponse {
		t.Fatal("seed response bound", err)
	}
	return response.StatusCode, data
}

func waitSeedApplication(t *testing.T, api *localAPI) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		code, body := seedApplicationRequest(t, api, http.MethodGet, "", nil, false)
		if code == 200 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("seed owner not ready", code, string(body))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestSeedOperatorAPIReviewsEverySignerAndApprovesOnlyExactContent(t *testing.T) {
	a, b := startPathApplication(t), startPathApplication(t)
	apiA, err := newLocalAPI(a.State)
	if err != nil {
		t.Fatal(err)
	}
	defer apiA.client.CloseIdleConnections()
	apiB, err := newLocalAPI(b.State)
	if err != nil {
		t.Fatal(err)
	}
	defer apiB.client.CloseIdleConnections()
	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodPost} {
		for _, path := range []string{"", "/review", "/import", "/enabled", "/export?key=x", "/sign", "/cosign"} {
			request, err := http.NewRequestWithContext(t.Context(), method, a.URL+"/_beacon/api/network/seeds"+path, nil)
			if err != nil {
				t.Fatal(err)
			}
			response, err := http.DefaultClient.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			_ = response.Body.Close()
			if response.StatusCode != http.StatusForbidden {
				t.Fatal("guest seed boundary", method, path, response.StatusCode)
			}
		}
	}
	waitSeedApplication(t, apiA)
	waitSeedApplication(t, apiB)
	if err := apiA.post(t.Context(), "/_beacon/api/network/paths", map[string]string{"mode": "internet"}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		var paths dashboard.DeliveryPaths
		if err := apiA.get(t.Context(), "/_beacon/api/network/paths", &paths); err != nil {
			t.Fatal(err)
		}
		if paths.Policy.Mode == "internet" && !paths.LAN.Running {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("transport did not stop")
		}
		time.Sleep(10 * time.Millisecond)
	}
	waitSeedApplication(t, apiA)
	m := seedApplicationManifest(t)
	code, wire := seedApplicationRequest(t, apiA, http.MethodPost, "/sign", map[string]any{"manifest": m}, true)
	if code != 200 {
		t.Fatal("sign", code, string(wire))
	}
	code, wire = seedApplicationRequest(t, apiB, http.MethodPost, "/cosign", map[string]any{"bundle": json.RawMessage(wire)}, true)
	if code != 200 {
		t.Fatal("cosign", code, string(wire))
	}
	code, raw := seedApplicationRequest(t, apiA, http.MethodPost, "/review", map[string]any{"bundle": json.RawMessage(wire)}, true)
	var review addressbook.SeedReview
	if code != 200 || json.Unmarshal(raw, &review) != nil || !review.Valid || len(review.Signers) != 2 {
		t.Fatal("complete review", code, string(raw))
	}
	for _, s := range review.Signers {
		if !s.Verified || len(s.PublicKey) != 64 {
			t.Fatal("signer evidence", s)
		}
	}
	if code, raw := seedApplicationRequest(t, apiA, http.MethodPost, "/import", map[string]any{"bundle": json.RawMessage(wire), "digest": review.Digest, "confirmed": false}, true); code != 400 {
		t.Fatal("unconfirmed import", code, string(raw))
	}
	if code, raw := seedApplicationRequest(t, apiA, http.MethodPost, "/import", map[string]any{"bundle": json.RawMessage(wire), "digest": strings.Repeat("0", 64), "confirmed": true}, true); code != 400 {
		t.Fatal("wrong review imported", code, string(raw))
	}
	var bad addressbook.SeedBundle
	if err := json.Unmarshal(wire, &bad); err != nil {
		t.Fatal(err)
	}
	bad.Signatures[1].Signature = strings.Repeat("0", 128)
	code, raw = seedApplicationRequest(t, apiA, http.MethodPost, "/review", map[string]any{"bundle": bad}, true)
	var mixed addressbook.SeedReview
	if code != 200 || json.Unmarshal(raw, &mixed) != nil || mixed.Valid || !mixed.Signers[0].Verified || mixed.Signers[1].Verified {
		t.Fatal("mixed signer evidence", code, string(raw))
	}
	if code, raw := seedApplicationRequest(t, apiA, http.MethodPost, "/import", map[string]any{"bundle": bad, "digest": mixed.Digest, "confirmed": true}, true); code != 400 {
		t.Fatal("partial proof imported", code, string(raw))
	}
	code, raw = seedApplicationRequest(t, apiA, http.MethodGet, "", nil, false)
	var before struct {
		Lists []addressbook.SeedSummary `json:"lists"`
	}
	if code != 200 || json.Unmarshal(raw, &before) != nil {
		t.Fatal("seed list response", code, string(raw))
	}
	before.Lists = explicitFixtureSeeds(t, before.Lists)
	if len(before.Lists) != 0 {
		t.Fatal("review/rejection changed store", code, string(raw))
	}
	if code, raw := seedApplicationRequest(t, apiA, http.MethodPost, "/import", map[string]any{"bundle": json.RawMessage(wire), "digest": review.Digest, "confirmed": true}, false); code != 403 {
		t.Fatal("missing CSRF imported", code, string(raw))
	}
	code, raw = seedApplicationRequest(t, apiA, http.MethodPost, "/import", map[string]any{"bundle": json.RawMessage(wire), "digest": review.Digest, "confirmed": true}, true)
	var saved addressbook.SeedSummary
	if code != 200 || json.Unmarshal(raw, &saved) != nil || !saved.Enabled || saved.Digest != review.Digest {
		t.Fatal("confirmed import", code, string(raw))
	}
	if code, raw := seedApplicationRequest(t, apiA, http.MethodGet, "/export?key="+review.Key, nil, false); code != 200 || !bytes.Equal(bytes.TrimSpace(raw), bytes.TrimSpace(wire)) {
		t.Fatal("public export changed signatures", code, string(raw))
	}
	code, raw = seedApplicationRequest(t, apiA, http.MethodPost, "/enabled", map[string]any{"key": review.Key, "enabled": false}, true)
	if code != 200 || json.Unmarshal(raw, &saved) != nil || saved.Enabled {
		t.Fatal("disable", code, string(raw))
	}
	for _, tc := range []struct {
		path, body string
		status     int
	}{
		{"/enabled", `{"key":"` + review.Key + `","enabled":false,"enabled":true}`, 400},
		{"/enabled", `{"key":"` + review.Key + `","Enabled":true}`, 400},
		{"/enabled", `{"key":"` + review.Key + `","enabled":null}`, 400},
		{"/sign", `{"manifest":` + strings.Replace(string(wire), `"manifest"`, `"Manifest"`, 1) + `}`, 400},
		{"/review", `{"bundle":"` + strings.Repeat("x", 41<<10) + `"}`, 413},
	} {
		if code, raw := seedApplicationRequest(t, apiA, http.MethodPost, tc.path, json.RawMessage(tc.body), true); code != tc.status {
			t.Fatal("seed envelope boundary", tc.path, code, string(raw))
		}
	}
	code, raw = seedApplicationRequest(t, apiA, http.MethodGet, "", nil, false)
	var after struct {
		Lists []addressbook.SeedSummary `json:"lists"`
	}
	if code != 200 || json.Unmarshal(raw, &after) != nil {
		t.Fatal("seed list response", code, string(raw))
	}
	after.Lists = explicitFixtureSeeds(t, after.Lists)
	if len(after.Lists) != 1 || after.Lists[0].Enabled {
		t.Fatal("rejected approval envelope changed state", code, string(raw))
	}
	if err := apiA.post(t.Context(), "/_beacon/api/network/paths", map[string]string{"mode": "beacon"}); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for {
		var paths dashboard.DeliveryPaths
		if err := apiA.get(t.Context(), "/_beacon/api/network/paths", &paths); err != nil {
			t.Fatal(err)
		}
		if paths.Policy.Mode == "beacon" && paths.LAN.Running {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("transport did not restart")
		}
		time.Sleep(10 * time.Millisecond)
	}
	waitSeedApplication(t, apiA)
	code, raw = seedApplicationRequest(t, apiA, http.MethodGet, "", nil, false)
	if code != 200 || json.Unmarshal(raw, &after) != nil {
		t.Fatal("seed list response", code, string(raw))
	}
	after.Lists = explicitFixtureSeeds(t, after.Lists)
	if len(after.Lists) != 1 || after.Lists[0].Enabled || after.Lists[0].Digest != review.Digest {
		t.Fatal("service restart lost disabled approval", code, string(raw))
	}
	var contacts struct {
		Contacts []dashboard.Contact `json:"contacts"`
	}
	if err := apiA.get(t.Context(), "/_beacon/api/contacts", &contacts); err != nil || len(contacts.Contacts) != 0 {
		t.Fatal("seed approval granted human trust", err)
	}
}

func TestSeedCLIUsesActualOperatorStoreWithExplicitDigestConfirmation(t *testing.T) {
	a := startPathApplication(t)
	api, err := newLocalAPI(a.State)
	if err != nil {
		t.Fatal(err)
	}
	defer api.client.CloseIdleConnections()
	waitSeedApplication(t, api)
	m := seedApplicationManifest(t)
	manifestPath, bundlePath := filepath.Join(t.TempDir(), "manifest.json"), filepath.Join(t.TempDir(), "bundle.json")
	data, _ := json.Marshal(m)
	if err := os.WriteFile(manifestPath, data, 0600); err != nil {
		t.Fatal(err)
	}
	command := func(args ...string) (int, []byte) {
		t.Helper()
		var out, errors bytes.Buffer
		code := areaCommand("network", append(append([]string{"seeds"}, args...), "--state", a.State), &out, &errors)
		if code != 0 {
			return code, errors.Bytes()
		}
		return code, out.Bytes()
	}
	code, wire := command("sign", manifestPath)
	if code != 0 {
		t.Fatal("CLI seed sign", string(wire))
	}
	if err := os.WriteFile(bundlePath, wire, 0600); err != nil {
		t.Fatal(err)
	}
	code, raw := command("review", bundlePath)
	var review addressbook.SeedReview
	if code != 0 || json.Unmarshal(raw, &review) != nil || !review.Valid {
		t.Fatal("CLI review", string(raw))
	}
	if code, _ := command("import", bundlePath); code == 0 {
		t.Fatal("CLI imported without exact approval")
	}
	if code, raw := command("import", bundlePath, "--confirm", review.Digest); code != 0 {
		t.Fatal("CLI import", string(raw))
	}
	if code, raw := command("disable", review.Key); code != 0 {
		t.Fatal("CLI disable", string(raw))
	}
	code, raw = command("list")
	var lists struct {
		Lists []addressbook.SeedSummary `json:"lists"`
	}
	if code != 0 || json.Unmarshal(raw, &lists) != nil {
		t.Fatal("CLI seed list response", string(raw))
	}
	lists.Lists = explicitFixtureSeeds(t, lists.Lists)
	if len(lists.Lists) != 1 || lists.Lists[0].Enabled {
		t.Fatal("CLI persisted state", string(raw))
	}
	if code, raw := command("export", review.Key); code != 0 || !json.Valid(raw) {
		t.Fatal("CLI export", string(raw))
	}
}
