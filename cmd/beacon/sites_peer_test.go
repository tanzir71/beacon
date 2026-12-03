package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	application "github.com/tanzir71/beacon/internal/app"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/sites/gateway"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	beaconr "github.com/tanzir71/beacon/internal/sites/server"
	"github.com/tanzir71/beacon/internal/sites/snapshot"
	"github.com/tanzir71/beacon/internal/ui"
)

func TestPeerSitesApplicationHTTPGrantSmoke(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	start := func() (*application.Runtime, *peerRuntime, *httptest.Server, string) {
		configuration := config.Default()
		peers, cleanup, err := newPeerRuntime(t.TempDir(), true, func() config.Config { return configuration })
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(cleanup)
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
		app, err := application.NewRuntime(application.RuntimeOptions{
			Sites: func(context.Context) (application.SitesResources, error) {
				return application.SitesResources{Options: beaconr.Options{Scanner: scanner.Options{Roots: []string{root}}, SnapshotIdentity: peers.identity, SnapshotDirectory: filepath.Join(t.TempDir(), "captures")}}, nil
			},
			Links: application.ServiceFunc(peers.runLinks), Events: peers.events, UI: ui.ServiceOptions{},
			PeerSites: gateway.Options{RoundTrip: peers.siteRoundTrip, Connected: peers.sitePeerConnected},
		})
		if err != nil {
			t.Fatal(err)
		}
		peers.siteHTTP = http.HandlerFunc(app.PeerSiteHTTP)
		if err := app.Start(ctx); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := app.Close(); err != nil {
				t.Error(err)
			}
		})
		server := httptest.NewServer(app.Handler())
		t.Cleanup(server.Close)
		address, _ := url.Parse(server.URL)
		server.Client().Transport = operatorTransport{base: server.Client().Transport, authority: address.Host, token: app.OperatorToken()}
		waitMessaging(ctx, t, func() bool { return app.StartupReady() && peers.links.Ready() && peers.contacts.Ready() })
		return app, peers, server, root
	}
	clientApp, client, clientAPI, _ := start()
	hostApp, host, api, root := start()
	if err := client.links.ConnectLAN(ctx, host.identity.PeerID().String(), host.links.Addresses()); err != nil {
		t.Fatal(err)
	}
	key := host.identity.NostrPublicKey().Hex()
	streamCall := func(method, path string) (*http.Response, []byte) {
		t.Helper()
		request, _ := http.NewRequestWithContext(ctx, method, "http://"+key+path, nil)
		request.Header.Set("Cookie", "private-session")
		request.Header.Set("Authorization", "private-authorization")
		response, err := client.links.RoundTripPeerHTTP(ctx, "beacon", key, request)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()
		body, _ := io.ReadAll(response.Body)
		return response, body
	}
	read := func(path string) (*http.Response, []byte) { return streamCall(http.MethodGet, path) }
	if response, _ := read("/shared/"); response.StatusCode != http.StatusForbidden {
		t.Fatal("discovered peer treated as saved contact")
	}
	invitation, err := client.contacts.CreateInvite(ctx, client.links.Addresses())
	if err != nil {
		t.Fatal(err)
	}
	if err := host.contacts.Accept(ctx, invitation.Text, "Private local petname"); err != nil {
		t.Fatal(err)
	}
	if response, _ := read("/shared/"); response.StatusCode != http.StatusForbidden {
		t.Fatal("LAN site escaped without session confirmation")
	}
	var status struct {
		CSRFToken string `json:"csrf_token"`
	}
	appJSON(ctx, t, api, "GET", "/_beacon/api/status", nil, "", &status)
	post := func(path string, body string) int {
		t.Helper()
		request, _ := http.NewRequestWithContext(ctx, "POST", api.URL+path, bytes.NewBufferString(body))
		request.Header.Set("X-Beacon-CSRF", status.CSRFToken)
		request.Header.Set("Origin", api.URL)
		request.Header.Set("Content-Type", "application/json")
		response, err := api.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		return response.StatusCode
	}
	const endpoint = "/_beacon/api/sites/peers"
	if code := post(endpoint+"/share", `{"slug":"shared","confirmed":false}`); code != http.StatusBadRequest {
		t.Fatal("missing confirmation", code)
	}
	if code := post(endpoint+"/share", `{"slug":"shared","confirmed":true}`); code != http.StatusOK {
		t.Fatal("share", code)
	}
	response, body := read("/shared/")
	if response.StatusCode != http.StatusOK || string(body) != "<p>shared unchanged</p>" || response.Header.Get("Content-Security-Policy") != peerhttp.Sandbox {
		t.Fatal("native peer site", response.StatusCode, string(body), response.Header)
	}
	if response, _ := read("/private/"); response.StatusCode != http.StatusForbidden {
		t.Fatal("one grant exposed a second site")
	}
	if response, _ := streamCall(http.MethodPost, "/_beacon/snapshots/private"); response.StatusCode != http.StatusForbidden {
		t.Fatal("snapshot bypassed per-site publication")
	}
	response, body = streamCall(http.MethodPost, "/_beacon/snapshots/shared")
	var publication snapshot.Publication
	if response.StatusCode != http.StatusAccepted || json.Unmarshal(body, &publication) != nil || len(publication.Job) != 32 {
		t.Fatal("native snapshot admission", response.StatusCode, string(body))
	}
	publicationPath := "/_beacon/snapshots/shared/" + publication.Job
	deadline := time.Now().Add(3 * time.Second)
	for publication.State == "running" {
		if time.Now().After(deadline) {
			t.Fatal("native snapshot did not finish")
		}
		time.Sleep(time.Millisecond)
		response, body = read(publicationPath)
		if response.StatusCode != http.StatusOK || json.Unmarshal(body, &publication) != nil {
			t.Fatal("native snapshot status", response.StatusCode, string(body))
		}
	}
	if publication.State != "ready" || bytes.Contains(body, []byte(root)) || bytes.Contains(body, []byte("Private local petname")) {
		t.Fatal("native snapshot preparation", string(body))
	}
	response, body = read(publicationPath + "/manifest?offset=0&size=" + strconv.Itoa(snapshot.ChunkBytes))
	proof, err := snapshot.Verify(body, key, "shared")
	if response.StatusCode != http.StatusOK || err != nil || proof.ID != publication.ID || len(proof.Manifest.Files) != 1 || response.Header.Get("X-Beacon-Snapshot-ID") != proof.ID {
		t.Fatal("secured signed manifest", response.StatusCode, err)
	}
	chunkPath := publicationPath + "/chunk?hash=" + proof.Manifest.Files[0].Chunks[0]
	response, body = read(chunkPath)
	if response.StatusCode != http.StatusOK || string(body) != "<p>shared unchanged</p>" || snapshot.Hash(body) != proof.Manifest.Files[0].BLAKE3 {
		t.Fatal("secured content-addressed chunk", response.StatusCode, string(body))
	}
	response, body = read("/_beacon/sites")
	var catalog peerhttp.Catalog
	if json.Unmarshal(body, &catalog) != nil || len(catalog.Sites) != 1 || catalog.Sites[0].Slug != "shared" || bytes.Contains(body, []byte(root)) || bytes.Contains(body, []byte("Private local petname")) {
		t.Fatal("private catalog data", string(body))
	}
	if response, _ := read("/_beacon/api/status"); response.StatusCode != http.StatusNotFound {
		t.Fatal("peer namespace exposed a dashboard route", response.StatusCode)
	}
	privateRequest, _ := http.NewRequestWithContext(ctx, "GET", api.URL+endpoint, nil)
	privateResponse, err := http.DefaultClient.Do(privateRequest)
	if err != nil {
		t.Fatal(err)
	}
	_ = privateResponse.Body.Close()
	if privateResponse.StatusCode != http.StatusForbidden {
		t.Fatal("peer sharing metadata bypassed operator boundary", privateResponse.StatusCode)
	}
	var clientStatus struct {
		CSRFToken string `json:"csrf_token"`
	}
	appJSON(ctx, t, clientAPI, "GET", "/_beacon/api/status", nil, "", &clientStatus)
	open := func(slug string) peerhttp.RemoteSite {
		t.Helper()
		payload, _ := json.Marshal(map[string]string{"peer": key, "slug": slug})
		var site peerhttp.RemoteSite
		appJSON(ctx, t, clientAPI, "POST", endpoint+"/open", payload, clientStatus.CSRFToken, &site)
		if !site.Live || gateway.Port(site) < 7400 || gateway.Port(site) > 7999 {
			t.Fatal("gateway not bound and proven", site)
		}
		return site
	}
	first := open("shared")
	if code := post(endpoint+"/share", `{"slug":"private","confirmed":true}`); code != http.StatusOK {
		t.Fatal("second site grant", code)
	}
	second := open("private")
	if first.GatewayURL == second.GatewayURL || open("shared").GatewayURL != first.GatewayURL {
		t.Fatal("remote sites reused an origin or moved ports", first, second)
	}
	browser := &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 5 * time.Second}
	defer browser.CloseIdleConnections()
	for _, site := range []peerhttp.RemoteSite{first, second} {
		response, err := browser.Get(site.GatewayURL)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if response.StatusCode != http.StatusOK || string(body) != "<p>"+site.Slug+" unchanged</p>" || response.Header.Get("Content-Security-Policy") != peerhttp.Sandbox {
			t.Fatal("browser gateway", response.StatusCode, string(body), response.Header)
		}
		response, err = browser.Get(site.LauncherURL)
		if err != nil {
			t.Fatal(err)
		}
		body, _ = io.ReadAll(response.Body)
		_ = response.Body.Close()
		if !bytes.Contains(body, []byte(key)) || !bytes.Contains(body, []byte("Live site")) || !bytes.Contains(body, []byte(`id="peer-site-open"`)) {
			t.Fatal("live launcher", string(body))
		}
	}
	worker, _ := http.NewRequestWithContext(ctx, "GET", first.GatewayURL+"sw.js", nil)
	worker.Header.Set("Service-Worker", "script")
	workerResponse, err := browser.Do(worker)
	if err != nil {
		t.Fatal(err)
	}
	_ = workerResponse.Body.Close()
	if workerResponse.StatusCode != http.StatusForbidden {
		t.Fatal("gateway allowed service worker")
	}
	if code := post(endpoint+"/stop", `{"slug":"shared"}`); code != http.StatusOK {
		t.Fatal("stop", code)
	}
	if response, _ := read("/shared/"); response.StatusCode != http.StatusForbidden {
		t.Fatal("stopped grant remained usable")
	}
	if response, _ := read(chunkPath); response.StatusCode != http.StatusForbidden {
		t.Fatal("snapshot authority survived sharing revocation")
	}
	if content, err := os.ReadFile(filepath.Join(root, "shared", "index.html")); err != nil || string(content) != "<p>shared unchanged</p>" {
		t.Fatal("site source changed", err)
	}
	if err := hostApp.Close(); err != nil {
		t.Fatal(err)
	}
	var known struct {
		Sites []peerhttp.RemoteSite `json:"sites"`
	}
	appJSON(ctx, t, clientAPI, "GET", endpoint+"/remote", nil, "", &known)
	if len(known.Sites) != 2 || known.Sites[0].Live || known.Sites[1].Live {
		t.Fatal("disconnected host retained a live label", known)
	}
	response, err = browser.Get(second.LauncherURL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(response.Body)
	_ = response.Body.Close()
	if bytes.Contains(body, []byte(`id="peer-site-open"`)) || !bytes.Contains(body, []byte("not reachable")) {
		t.Fatal("offline launcher offered a live link", string(body))
	}
	if err := clientApp.Close(); err != nil {
		t.Fatal(err)
	}
	for _, site := range []peerhttp.RemoteSite{first, second} {
		u, _ := url.Parse(site.GatewayURL)
		conn, err := net.DialTimeout("tcp", u.Host, 100*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			t.Fatal("gateway listener escaped Sites shutdown", site)
		}
	}
}
