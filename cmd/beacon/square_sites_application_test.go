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

	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/squares"
)

func TestSquareSitesApplicationSmoke(t *testing.T) {
	root := t.TempDir()
	for _, slug := range []string{"shared", "private"} {
		folder := filepath.Join(root, slug)
		if err := os.Mkdir(folder, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, "index.html"), []byte("<p>"+slug+" unchanged</p>"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	host := startPathApplicationConfigured(t, t.TempDir(), func(c *config.Config) { c.Server.AppsRoots = []string{root} })
	viewer := startPathApplication(t)
	hostAPI, err := newLocalAPI(host.State)
	if err != nil {
		t.Fatal(err)
	}
	defer hostAPI.client.CloseIdleConnections()
	viewerAPI, err := newLocalAPI(viewer.State)
	if err != nil {
		t.Fatal(err)
	}
	defer viewerAPI.client.CloseIdleConnections()
	const scope = "network:site-smoke"
	post := func(api *localAPI, path string, payload any) {
		t.Helper()
		api.token = ""
		if err := api.post(t.Context(), path, payload); err != nil {
			t.Fatal(path, err)
		}
	}
	join := func(api *localAPI) {
		post(api, "/_beacon/api/squares/join", map[string]any{"scope": scope, "confirmed": true})
	}
	for _, api := range []*localAPI{hostAPI, viewerAPI} {
		deadline := time.Now().Add(5 * time.Second)
		for {
			var view events.SquareSnapshot
			err := api.get(t.Context(), "/_beacon/api/squares", &view)
			if err == nil && view.Available {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("Squares not ready", err)
			}
			time.Sleep(10 * time.Millisecond)
		}
		join(api)
	}
	const shares = "/_beacon/api/sites/peers/squares"
	var listing squares.Post
	hostAPI.token = ""
	if err := hostAPI.postJSONStatus(t.Context(), shares+"/share", map[string]any{"slug": "shared", "scope": scope, "confirmed": false}, &listing, http.StatusAccepted); err == nil {
		t.Fatal("site shared without separate confirmation")
	}
	share := func() squares.Post {
		t.Helper()
		var value squares.Post
		var output, diagnostic bytes.Buffer
		if code := areaCommand("sites", []string{"square-share", "shared", scope, "--confirm", "public", "--state", host.State}, &output, &diagnostic); code != 0 {
			t.Fatal("public share CLI", code, diagnostic.String())
		}
		if err := json.Unmarshal(output.Bytes(), &value); err != nil {
			t.Fatal(err)
		}
		if value.Site == nil || value.Site.Slug != "shared" || value.Site.Scope != scope {
			t.Fatal("missing signed listing", value)
		}
		deadline := time.Now().Add(20 * time.Second)
		for {
			var view events.SquareSnapshot
			if err := viewerAPI.get(t.Context(), "/_beacon/api/squares?scope="+scope, &view); err != nil {
				t.Fatal(err)
			}
			for _, received := range view.Posts {
				if received.ID == value.ID && received.Site != nil && *received.Site == *value.Site {
					return value
				}
			}
			if time.Now().After(deadline) {
				t.Fatal("listing did not cross native stream", view)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	listing = share()
	open := func(id string) (peerhttp.RemoteSite, error) {
		viewerAPI.token = ""
		var site peerhttp.RemoteSite
		err := viewerAPI.postJSON(t.Context(), "/_beacon/api/squares/open-site", map[string]string{"id": id}, &site)
		return site, err
	}
	var gateway peerhttp.RemoteSite
	var opened, openDiagnostic bytes.Buffer
	if code := areaCommand("messages", []string{"squares", "open-site", listing.ID, "--state", viewer.State}, &opened, &openDiagnostic); code != 0 {
		t.Fatal("public non-contact CLI open", code, openDiagnostic.String())
	}
	if err := json.Unmarshal(opened.Bytes(), &gateway); err != nil {
		t.Fatal(err)
	}
	if !gateway.Live || gateway.Saved || gateway.Scope != scope || gateway.Listing != listing.ID || validatePeerLauncher(gateway, listing.Author, "shared") != nil {
		t.Fatal("public gateway facts", gateway)
	}
	browser := &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 3 * time.Second}
	defer browser.CloseIdleConnections()
	read := func(site peerhttp.RemoteSite) bool {
		t.Helper()
		response, err := browser.Get(site.GatewayURL)
		if err != nil {
			return false
		}
		defer response.Body.Close()
		body, _ := io.ReadAll(response.Body)
		return response.StatusCode == http.StatusOK && string(body) == "<p>shared unchanged</p>" && response.Header.Get("Content-Security-Policy") == peerhttp.Sandbox
	}
	if !read(gateway) {
		t.Fatal("public gateway changed site payload or sandbox")
	}
	// Joining another scope must not revoke this site's independent scope lease.
	post(hostAPI, "/_beacon/api/squares/join", map[string]any{"scope": "area:other-site-smoke", "confirmed": true})
	if !read(gateway) {
		t.Fatal("joining another scope revoked public site")
	}
	post(hostAPI, "/_beacon/api/squares/leave", map[string]string{"scope": scope})
	if read(gateway) {
		t.Fatal("leaving scope preserved public source access")
	}
	join(hostAPI)
	if _, err := open(listing.ID); err == nil {
		t.Fatal("rejoining resurrected old site consent")
	}
	newListing := share()
	if newListing.Site.Nonce == listing.Site.Nonce {
		t.Fatal("new consent reused old capability")
	}
	newGateway, err := open(newListing.ID)
	if err != nil || newGateway.GatewayURL == gateway.GatewayURL || !read(newGateway) {
		t.Fatal("fresh consent lacked a new working origin", err, newGateway)
	}
	post(viewerAPI, "/_beacon/api/squares/leave", map[string]string{"scope": scope})
	deadline := time.Now().Add(time.Second)
	for {
		response, err := browser.Get(newGateway.LauncherURL)
		if err != nil {
			break
		}
		response.Body.Close()
		if time.Now().After(deadline) {
			t.Fatal("viewer leave did not retire gateway")
		}
		time.Sleep(10 * time.Millisecond)
	}
	join(viewerAPI)
	response, err := browser.Get(newGateway.LauncherURL)
	if err == nil {
		response.Body.Close()
		t.Fatal("viewer rejoin resurrected retired origin")
	}
	for _, api := range []*localAPI{hostAPI, viewerAPI} {
		var result struct {
			Contacts []any `json:"contacts"`
		}
		if err := api.get(t.Context(), "/_beacon/api/contacts", &result); err != nil || len(result.Contacts) != 0 {
			t.Fatal("public site silently added contacts", err, result)
		}
	}
}

func TestSquareSitesBrowserFixture(t *testing.T) {
	directory := os.Getenv("BEACON_SQUARE_SITE_BROWSER_DIRECTORY")
	if directory == "" {
		t.Skip("requires owned browser coordination")
	}
	control, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer control.Close()
	root := t.TempDir()
	folder := filepath.Join(root, "public-demo")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	content := `<!doctype html><html><head><meta charset="utf-8"><title>Public site smoke</title></head><body><h1>Public site smoke</h1><script>window.squareSiteLoaded=true;try{window.squareCookie=document.cookie}catch{window.squareCookie='blocked'}</script></body></html>`
	if err := os.WriteFile(filepath.Join(folder, "index.html"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	source := startPathApplicationConfigured(t, t.TempDir(), func(c *config.Config) { c.Server.AppsRoots = []string{root} })
	viewer := startPathApplication(t)
	wire, err := json.Marshal(map[string]any{"source": source, "viewer": viewer, "scope": "network:site-browser-smoke"})
	if err != nil {
		t.Fatal(err)
	}
	if err := control.WriteFile("session.json", wire, 0600); err != nil {
		t.Fatal(err)
	}
	deadline := time.NewTimer(90 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-deadline.C:
			t.Fatal("public site browser did not finish")
		case <-ticker.C:
			if _, err := control.Stat("stop"); err == nil {
				return
			}
		}
	}
}
