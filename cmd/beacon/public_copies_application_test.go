package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/sites/snapshot"
	"github.com/tanzir71/beacon/internal/squares"
)

func squareCLI(t *testing.T, state string, target any, args ...string) {
	t.Helper()
	var output, diagnostic bytes.Buffer
	argv := append([]string{"squares"}, args...)
	argv = append(argv, "--state", state)
	if code := areaCommand("messages", argv, &output, &diagnostic); code != 0 {
		t.Fatal(args, code, diagnostic.String())
	}
	if target != nil {
		if err := json.Unmarshal(output.Bytes(), target); err != nil {
			t.Fatal(err, output.String())
		}
	}
}
func awaitPublicPost(t *testing.T, api *localAPI, scope, id string) squares.Post {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		var view events.SquareSnapshot
		if err := api.get(t.Context(), "/_beacon/api/squares?scope="+scope, &view); err != nil {
			t.Fatal(err)
		}
		for _, post := range view.Posts {
			if post.ID == id {
				return post
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("public listing did not arrive", id, view)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
func awaitCopyJobState(t *testing.T, api *localAPI, id, want string) {
	t.Helper()
	deadline := time.Now().Add(6 * time.Second)
	for {
		var state snapshot.KeptState
		if err := api.get(t.Context(), "/_beacon/api/sites/peers/saved", &state); err != nil {
			t.Fatal(err)
		}
		if state.Job != nil && state.Job.ID == id && state.Job.State == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("public copy job state", want, state)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
func startPublicCopySource(t *testing.T) (pathApplication, pathApplication, string, squares.Post) {
	t.Helper()
	root := t.TempDir()
	folder := filepath.Join(root, "public-copy-demo")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	content := `<!doctype html><html><head><meta charset="utf-8"><title>Public saved copy</title></head><body><h1>Public saved copy</h1><p>The original host can be offline.</p><script>window.publicSavedCopyLoaded=true</script></body></html>`
	if err := os.WriteFile(filepath.Join(folder, "index.html"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	source := startPathApplicationConfigured(t, t.TempDir(), func(c *config.Config) { c.Server.AppsRoots = []string{root} })
	keeper := startPathApplication(t)
	scope := "network:public-copy-" + strings.ToLower(rand.Text())
	for _, app := range []pathApplication{source, keeper} {
		squareCLI(t, app.State, nil, "join", scope, "--confirm", "public")
	}
	var listing squares.Post
	copyCommand(t, source.State, &listing, "square-share", "public-copy-demo", scope, "--confirm", "public")
	api, err := newLocalAPI(keeper.State)
	if err != nil {
		t.Fatal(err)
	}
	defer api.client.CloseIdleConnections()
	awaitPublicPost(t, api, scope, listing.ID)
	return source, keeper, scope, listing
}

func TestPublicSavedCopiesApplicationSmoke(t *testing.T) {
	source, keeper, scope, listing := startPublicCopySource(t)
	apiK, err := newLocalAPI(keeper.State)
	if err != nil {
		t.Fatal(err)
	}
	defer apiK.client.CloseIdleConnections()
	var job snapshot.KeepJob
	squareCLI(t, keeper.State, &job, "keep-site", listing.ID)
	copy := waitCompleteCopy(t, apiK, job.ID)
	if copy.Peer != listing.Author || copy.Slug != listing.Site.Slug || job.Scope != scope || job.Listing != listing.ID {
		t.Fatal("public source Keep lost authority or signer", job, copy)
	}
	source.Stop()
	viewer := startPathApplication(t)
	apiV, err := newLocalAPI(viewer.State)
	if err != nil {
		t.Fatal(err)
	}
	defer apiV.client.CloseIdleConnections()
	squareCLI(t, viewer.State, nil, "join", scope, "--confirm", "public")
	var rejected, diagnostic bytes.Buffer
	if code := areaCommand("sites", []string{"square-copy-share", copy.ID, scope, "--state", keeper.State}, &rejected, &diagnostic); code != 2 {
		t.Fatal("copy publicly shared without consent", code)
	}
	var offered squares.Post
	copyCommand(t, keeper.State, &offered, "square-copy-share", copy.ID, scope, "--confirm", "public")
	if offered.Copy == nil || offered.Copy.ID != copy.ID || offered.Copy.Signer != listing.Author || offered.Copy.AsOf != copy.AsOf || offered.Author == listing.Author {
		t.Fatal("keeper changed the original signed identity", offered, copy)
	}
	got := awaitPublicPost(t, apiV, scope, offered.ID)
	if got.Copy == nil || *got.Copy != *offered.Copy {
		t.Fatal("public copy announcement changed", got)
	}
	squareCLI(t, viewer.State, &job, "keep-site", offered.ID)
	received := waitCompleteCopy(t, apiV, job.ID)
	if received != copy || job.Peer != listing.Author || job.Provider != offered.Author || job.Scope != scope {
		t.Fatal("public keeper transfer changed signer/provider", received, job)
	}
	for _, api := range []*localAPI{apiK, apiV} {
		var book struct {
			Contacts []any `json:"contacts"`
		}
		if err := api.get(t.Context(), "/_beacon/api/contacts", &book); err != nil || len(book.Contacts) != 0 {
			t.Fatal("public copy silently created contacts", book, err)
		}
	}
	var gateway peerhttp.RemoteSite
	if err := apiV.postJSON(t.Context(), "/_beacon/api/sites/peers/open-copy", map[string]string{"peer": copy.Peer, "slug": copy.Slug}, &gateway); err != nil {
		t.Fatal(err)
	}
	if gateway.Live || !gateway.Saved || gateway.SavedID != copy.ID || gateway.SavedAt != copy.AsOf {
		t.Fatal("public copy was labelled live", gateway)
	}
	response, err := http.Get(gateway.GatewayURL)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Security-Policy") != peerhttp.Sandbox {
		t.Fatal("public saved gateway", response.StatusCode)
	}
	squareCLI(t, keeper.State, nil, "join", "area:independent-copy", "--confirm", "public")
	var shared struct {
		Copies []squares.SharedCopy `json:"copies"`
	}
	copyCommand(t, keeper.State, &shared, "square-copy-shared")
	if len(shared.Copies) != 1 {
		t.Fatal("another scope join revoked copy consent", shared)
	}
	squareCLI(t, keeper.State, nil, "leave", scope)
	squareCLI(t, keeper.State, nil, "join", scope, "--confirm", "public")
	copyCommand(t, keeper.State, &shared, "square-copy-shared")
	if len(shared.Copies) != 0 {
		t.Fatal("rejoin resurrected public copy grant", shared)
	}
	squareCLI(t, viewer.State, &job, "keep-site", offered.ID)
	awaitCopyJobState(t, apiV, job.ID, "failed")
	var fresh squares.Post
	copyCommand(t, keeper.State, &fresh, "square-copy-share", copy.ID, scope, "--confirm", "public")
	if fresh.Copy.Nonce == offered.Copy.Nonce {
		t.Fatal("public copy re-share reused the old nonce")
	}
	awaitPublicPost(t, apiV, scope, fresh.ID)
	squareCLI(t, viewer.State, &job, "keep-site", fresh.ID)
	waitCompleteCopy(t, apiV, job.ID)
	keeper.Stop()
	squareCLI(t, viewer.State, &job, "keep-site", fresh.ID)
	awaitCopyJobState(t, apiV, job.ID, "waiting")
	squareCLI(t, viewer.State, nil, "leave", scope)
	awaitCopyJobState(t, apiV, job.ID, "canceled")
}

func TestSquarePostIDsNeedNoCurvePoint(t *testing.T) {
	for _, action := range []string{"open-site", "keep-site"} {
		var output, diagnostic bytes.Buffer
		code := areaCommand("messages", []string{"squares", action, strings.Repeat("f", 64), "--state", filepath.Join(t.TempDir(), "missing-state.json")}, &output, &diagnostic)
		if code != 1 {
			t.Fatal("valid post ID was rejected as a public key", action, code, diagnostic.String())
		}
	}
}

func TestPublicSavedCopiesBrowserFixture(t *testing.T) {
	directory := os.Getenv("BEACON_PUBLIC_COPIES_BROWSER_DIRECTORY")
	if directory == "" {
		t.Skip("requires owned browser coordination")
	}
	control, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer control.Close()
	source, keeper, scope, listing := startPublicCopySource(t)
	viewer := startPathApplication(t)
	squareCLI(t, viewer.State, nil, "join", scope, "--confirm", "public")
	wire, err := json.Marshal(map[string]any{"source": source, "keeper": keeper, "viewer": viewer, "scope": scope, "listing": listing})
	if err != nil {
		t.Fatal(err)
	}
	if err := control.WriteFile("session.json", wire, 0600); err != nil {
		t.Fatal(err)
	}
	deadline := time.NewTimer(100 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-deadline.C:
			t.Fatal("public saved copies browser did not finish")
		case <-ticker.C:
			if _, err := control.Stat("stop-source"); err == nil {
				source.Stop()
				if err := control.Remove("stop-source"); err != nil {
					t.Fatal(err)
				}
				if err := control.WriteFile("source-stopped", []byte("stopped"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := control.Stat("stop"); err == nil {
				return
			}
		}
	}
}
