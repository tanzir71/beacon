package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/sites/snapshot"
)

func TestPeerSiteCLIGrantSmoke(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "demo")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "index.html"), []byte("<p>CLI peer sharing</p>"), 0600); err != nil {
		t.Fatal(err)
	}
	app := startPathApplicationConfigured(t, t.TempDir(), func(c *config.Config) { c.Server.AppsRoots = []string{root} })
	cli := func(want int, args ...string) []peerhttp.Site {
		t.Helper()
		var out, diagnostic bytes.Buffer
		code := areaCommand("sites", append(args, "--state", app.State), &out, &diagnostic)
		if code != want {
			t.Fatal(args, code, diagnostic.String())
		}
		if want != 0 {
			return nil
		}
		var result struct {
			Sites []peerhttp.Site `json:"sites"`
		}
		if err := json.Unmarshal(out.Bytes(), &result); err != nil || bytes.Contains(out.Bytes(), []byte(root)) {
			t.Fatal("sharing projection", out.String(), err)
		}
		return result.Sites
	}
	if sites := cli(0, "shared"); len(sites) != 0 {
		t.Fatal("implicit session grant", sites)
	}
	cli(2, "share", "demo")
	if sites := cli(0, "share", "demo", "--confirm", "peers"); len(sites) != 1 || sites[0].Slug != "demo" {
		t.Fatal("explicit share", sites)
	}
	viewer := startPathApplication(t)
	peer := acceptPeerSiteContacts(t, viewer, app)
	deadline := time.Now().Add(10 * time.Second)
	for {
		var out, diagnostic bytes.Buffer
		code := areaCommand("sites", []string{"remote-list", "--peer", peer, "--state", viewer.State}, &out, &diagnostic)
		if code == 0 {
			var catalog peerhttp.Catalog
			if json.Unmarshal(out.Bytes(), &catalog) != nil || len(catalog.Sites) != 1 || catalog.Sites[0].Slug != "demo" {
				t.Fatal("remote catalog", out.String())
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("remote catalog never became available", diagnostic.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	var out, diagnostic bytes.Buffer
	var opened string
	code := areaCommandWithOpener("sites", []string{"remote-open", "demo", "--peer", peer, "--state", viewer.State}, &out, &diagnostic, func(target string) error { opened = target; return nil })
	var site peerhttp.RemoteSite
	if code != 0 || json.Unmarshal(out.Bytes(), &site) != nil || validatePeerLauncher(site, peer, "demo") != nil || opened != site.LauncherURL {
		t.Fatal("remote launcher command", code, diagnostic.String(), out.String(), opened)
	}
	response, err := http.Get(opened)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatal("remote launcher was not listening", response.StatusCode)
	}
	viewerAPI, err := newLocalAPI(viewer.State)
	if err != nil {
		t.Fatal(err)
	}
	defer viewerAPI.client.CloseIdleConnections()
	const endpoint = "/_beacon/api/sites/peers"
	copyCLI := func(target any, args ...string) {
		t.Helper()
		var out, diagnostic bytes.Buffer
		code := areaCommandWithOpener("sites", append(args, "--state", viewer.State), &out, &diagnostic, func(target string) error { opened = target; return nil })
		if code != 0 || json.Unmarshal(out.Bytes(), target) != nil {
			t.Fatal("saved-site command", args, code, diagnostic.String(), out.String())
		}
	}
	var keeping snapshot.KeepJob
	copyCLI(&keeping, "keep", "demo", "--peer", peer)
	var saved snapshot.KeptState
	deadline = time.Now().Add(8 * time.Second)
	for {
		if err := viewerAPI.get(t.Context(), endpoint+"/saved", &saved); err != nil {
			t.Fatal(err)
		}
		if saved.Job != nil && saved.Job.State == "completed" {
			break
		}
		if time.Now().After(deadline) || saved.Job != nil && saved.Job.State == "failed" {
			t.Fatal("actual Keep job", saved)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(saved.Sites) != 1 || !saved.Sites[0].Complete {
		t.Fatal("unverified copy appeared ready", saved)
	}
	var initialCopy peerhttp.RemoteSite
	if err := viewerAPI.postJSON(t.Context(), endpoint+"/open-copy", map[string]string{"peer": peer, "slug": "demo"}, &initialCopy); err != nil || !initialCopy.Saved || initialCopy.GatewayURL == site.GatewayURL {
		t.Fatal("live and saved copies shared an active origin", initialCopy, err)
	}
	if sites := cli(0, "unshare", "demo"); len(sites) != 0 {
		t.Fatal("stop grant", sites)
	}
	app.Stop()
	viewer.Stop()
	viewer = startPathApplicationIn(t, filepath.Dir(viewer.State))
	viewerAPI, err = newLocalAPI(viewer.State)
	if err != nil {
		t.Fatal(err)
	}
	defer viewerAPI.client.CloseIdleConnections()
	copyCLI(&saved, "copies")
	if len(saved.Sites) != 1 || !saved.Sites[0].Complete {
		t.Fatal("saved copy lost on actual restart", saved)
	}
	var copy peerhttp.RemoteSite
	if err := viewerAPI.postJSON(t.Context(), endpoint+"/open", map[string]string{"peer": peer, "slug": "demo"}, &copy); err != nil {
		t.Fatal(err)
	}
	if copy.Live || !copy.Saved || copy.SavedID != saved.Sites[0].ID || copy.SavedAt != saved.Sites[0].AsOf || validatePeerLauncher(copy, peer, "demo") != nil {
		t.Fatal("saved/live origin or evidence confused", copy)
	}
	response, err = http.Get(copy.LauncherURL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if !bytes.Contains(body, []byte("Saved copy")) || !bytes.Contains(body, []byte("as of:")) || bytes.Contains(body, []byte("Live site")) || !bytes.Contains(body, []byte(`id="peer-site-open"`)) {
		t.Fatal("offline launcher label", string(body))
	}
	response, err = http.Get(copy.GatewayURL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(response.Body)
	_ = response.Body.Close()
	if string(body) != "<p>CLI peer sharing</p>" || response.Header.Get("Content-Security-Policy") != peerhttp.Sandbox || response.Header.Get("X-Beacon-Saved-Copy") != copy.SavedID {
		t.Fatal("offline saved document", response.StatusCode, string(body), response.Header)
	}
	response, err = http.Post(copy.GatewayURL, "text/plain", bytes.NewReader([]byte("must not submit")))
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatal("saved copy accepted mutation", response.StatusCode)
	}
	var explicitCopy peerhttp.RemoteSite
	copyCLI(&explicitCopy, "open-copy", "demo", "--peer", peer)
	if explicitCopy.SavedID != copy.SavedID || opened != explicitCopy.LauncherURL {
		t.Fatal("explicit saved copy command", explicitCopy, opened)
	}
	// The host is stopped. A new save waits on the existing policy backoff;
	// cancellation must interrupt that timer while preserving the complete copy.
	copyCLI(&keeping, "keep", "demo", "--peer", peer)
	awaitState := func(state string) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for {
			if err := viewerAPI.get(t.Context(), endpoint+"/saved", &saved); err != nil {
				t.Fatal(err)
			}
			if saved.Job != nil && saved.Job.ID == keeping.ID && saved.Job.State == state {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal("saved-copy job did not reach state", state, saved)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	awaitState("waiting")
	var canceled struct {
		ID string `json:"id"`
	}
	copyCLI(&canceled, "cancel-copy", keeping.ID)
	awaitState("canceled")
	if len(saved.Sites) != 1 || !saved.Sites[0].Complete || saved.Sites[0].ID != copy.SavedID {
		t.Fatal("cancellation discarded an existing verified copy", saved)
	}
	var forgotten struct {
		ID string `json:"id"`
	}
	copyCLI(&forgotten, "forget-copy", copy.SavedID)
	response, err = http.Get(copy.GatewayURL)
	if err == nil {
		_ = response.Body.Close()
		t.Fatal("forgotten copy origin remained listening", response.StatusCode)
	}
}
