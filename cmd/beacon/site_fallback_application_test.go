package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/sites/snapshot"
	"github.com/tanzir71/beacon/internal/squares"
)

func requestFallback(t *testing.T, api *localAPI, path string, body any) snapshot.KeepJob {
	t.Helper()
	var job snapshot.KeepJob
	if err := api.postJSONStatus(t.Context(), path, body, &job, http.StatusAccepted); err != nil {
		t.Fatal("fallback was not accepted as owned work", err)
	}
	if !job.Automatic || job.ID == "" {
		t.Fatal("pending fallback advertised no job", job)
	}
	return job
}

func TestSiteFallbackBrowserFixture(t *testing.T) {
	directory := os.Getenv("BEACON_SITE_FALLBACK_BROWSER_DIRECTORY")
	if directory == "" {
		t.Skip("requires owned browser coordination")
	}
	control, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer control.Close()
	source, keeper, scope, listing := startPublicCopySource(t)
	apiK, err := newLocalAPI(keeper.State)
	if err != nil {
		t.Fatal(err)
	}
	defer apiK.client.CloseIdleConnections()
	var job snapshot.KeepJob
	squareCLI(t, keeper.State, &job, "keep-site", listing.ID)
	copy := waitCompleteCopy(t, apiK, job.ID)
	viewer := startPathApplication(t)
	apiV, err := newLocalAPI(viewer.State)
	if err != nil {
		t.Fatal(err)
	}
	defer apiV.client.CloseIdleConnections()
	squareCLI(t, viewer.State, nil, "join", scope, "--confirm", "public")
	awaitPublicPost(t, apiV, scope, listing.ID)
	source.Stop()
	var first, fresh squares.Post
	copyCommand(t, keeper.State, &first, "square-copy-share", copy.ID, scope, "--confirm", "public")
	copyCommand(t, keeper.State, &fresh, "square-copy-share", copy.ID, scope, "--confirm", "public")
	wire, err := json.Marshal(map[string]any{"viewer": viewer, "scope": scope, "listing": listing})
	if err != nil {
		t.Fatal(err)
	}
	if err := control.WriteFile("session.json", wire, 0600); err != nil {
		t.Fatal(err)
	}
	deadline := time.NewTimer(80 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-deadline.C:
			t.Fatal("automatic fallback browser did not finish")
		case <-ticker.C:
			if _, err := control.Stat("stop"); err == nil {
				return
			}
		}
	}
}
func TestContactSiteFallbackApplicationSmoke(t *testing.T) {
	keeper, viewer, sourceKey, _, copy := startCopyDistribution(t)
	api, err := newLocalAPI(viewer.State)
	if err != nil {
		t.Fatal(err)
	}
	defer api.client.CloseIdleConnections()
	const root = "/_beacon/api/sites/peers"
	job := requestFallback(t, api, root+"/open", map[string]string{"peer": sourceKey, "slug": copy.Slug})
	awaitCopyJobState(t, api, job.ID, "failed")
	var offered snapshot.Offer
	copyCommand(t, keeper.State, &offered, "share-copy", copy.ID, "--confirm", "peers")
	var site peerhttp.RemoteSite
	var output, diagnostic bytes.Buffer
	var launched string
	if code := areaCommandWithOpener("sites", []string{"remote-open", copy.Slug, "--peer", sourceKey, "--state", viewer.State}, &output, &diagnostic, func(target string) error { launched = target; return nil }); code != 0 || json.Unmarshal(output.Bytes(), &site) != nil || site.SavedID != copy.ID || launched != site.LauncherURL {
		t.Fatal("CLI did not await and open verified fallback", code, diagnostic.String(), output.String())
	}
	if err := api.postJSON(t.Context(), root+"/open", map[string]string{"peer": sourceKey, "slug": copy.Slug}, &site); err != nil || !site.Saved || site.Live || site.SavedID != copy.ID {
		t.Fatal("verified fallback did not become a saved origin", site, err)
	}
}
func TestPublicSiteFallbackApplicationSmoke(t *testing.T) {
	source, keeper, scope, listing := startPublicCopySource(t)
	apiK, err := newLocalAPI(keeper.State)
	if err != nil {
		t.Fatal(err)
	}
	defer apiK.client.CloseIdleConnections()
	var job snapshot.KeepJob
	squareCLI(t, keeper.State, &job, "keep-site", listing.ID)
	copy := waitCompleteCopy(t, apiK, job.ID)
	viewer := startPathApplication(t)
	apiV, err := newLocalAPI(viewer.State)
	if err != nil {
		t.Fatal(err)
	}
	defer apiV.client.CloseIdleConnections()
	squareCLI(t, viewer.State, nil, "join", scope, "--confirm", "public")
	awaitPublicPost(t, apiV, scope, listing.ID)
	source.Stop()
	const other = "area:auto-copy-other"
	for _, app := range []pathApplication{keeper, viewer} {
		squareCLI(t, app.State, nil, "join", other, "--confirm", "public")
	}
	var ignored squares.Post
	copyCommand(t, keeper.State, &ignored, "square-copy-share", copy.ID, other, "--confirm", "public")
	job = requestFallback(t, apiV, "/_beacon/api/squares/open-site", map[string]string{"id": listing.ID})
	awaitCopyJobState(t, apiV, job.ID, "failed")
	var first, fresh squares.Post
	copyCommand(t, keeper.State, &first, "square-copy-share", copy.ID, scope, "--confirm", "public")
	copyCommand(t, keeper.State, &fresh, "square-copy-share", copy.ID, scope, "--confirm", "public")
	job = requestFallback(t, apiV, "/_beacon/api/squares/open-site", map[string]string{"id": listing.ID})
	received := waitCompleteCopy(t, apiV, job.ID)
	if received != copy {
		t.Fatal("public automatic fallback changed original proof", received, copy)
	}
	var state snapshot.KeptState
	if err := apiV.get(t.Context(), "/_beacon/api/sites/peers/saved", &state); err != nil || state.Job == nil || state.Job.Listing != fresh.ID {
		t.Fatal("automatic lookup reused an old revoked nonce", state, err)
	}
	var opened peerhttp.RemoteSite
	if err := apiV.postJSON(t.Context(), "/_beacon/api/squares/open-site", map[string]string{"id": listing.ID}, &opened); err != nil || !opened.Saved || opened.Live || opened.Scope != scope || opened.Listing != listing.ID {
		t.Fatal("public local fallback lost scope or saved label", opened, err)
	}
	if validatePeerLauncher(opened, listing.Author, copy.Slug) != nil {
		t.Fatal("unverified fallback origin", opened)
	}
}
