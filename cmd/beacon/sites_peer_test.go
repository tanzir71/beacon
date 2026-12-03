package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	application "github.com/tanzir71/beacon/internal/app"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	beaconr "github.com/tanzir71/beacon/internal/sites/server"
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
				return application.SitesResources{Options: beaconr.Options{Scanner: scanner.Options{Roots: []string{root}}}}, nil
			},
			Links: application.ServiceFunc(peers.runLinks), Events: peers.events, UI: ui.ServiceOptions{},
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
	_, client, _, _ := start()
	_, host, api, root := start()
	if err := client.links.ConnectLAN(ctx, host.identity.PeerID().String(), host.links.Addresses()); err != nil {
		t.Fatal(err)
	}
	key := host.identity.NostrPublicKey().Hex()
	read := func(path string) (*http.Response, []byte) {
		t.Helper()
		request, _ := http.NewRequestWithContext(ctx, "GET", "http://"+key+path, nil)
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
	if code := post(endpoint+"/stop", `{"slug":"shared"}`); code != http.StatusOK {
		t.Fatal("stop", code)
	}
	if response, _ := read("/shared/"); response.StatusCode != http.StatusForbidden {
		t.Fatal("stopped grant remained usable")
	}
	if content, err := os.ReadFile(filepath.Join(root, "shared", "index.html")); err != nil || string(content) != "<p>shared unchanged</p>" {
		t.Fatal("site source changed", err)
	}
}
