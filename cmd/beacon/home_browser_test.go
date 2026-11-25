package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	application "github.com/tanzir71/beacon/internal/app"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	beaconr "github.com/tanzir71/beacon/internal/sites/server"
	"github.com/tanzir71/beacon/internal/ui"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

// Opt-in local fixture for the browser -> API -> real Links/Events flow. Its
// coordination file carries short-lived operator capabilities and is never
// logged or served. Normal gate runs skip it; the ordinary integration tests
// exercise the same application owners without a browser.
func TestHomeBrowserApplicationFixture(t *testing.T) {
	directory := os.Getenv("BEACON_HOME_BROWSER_DIRECTORY")
	if directory == "" {
		t.Skip("requires the owned live-browser fixture directory")
	}
	control, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = control.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	start := func(name string) (*application.Runtime, *peerRuntime, *httptest.Server) {
		configuration := config.Default()
		configuration.People.DisplayName = name
		peers, cleanup, err := newPeerRuntime(t.TempDir(), true, func() config.Config { return configuration })
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(cleanup)
		sites := t.TempDir()
		if err := os.Mkdir(filepath.Join(sites, "notes"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(sites, "notes", "index.html"), []byte("<h1>Local fixture notes</h1>"), 0600); err != nil {
			t.Fatal(err)
		}
		app, err := application.NewRuntime(application.RuntimeOptions{Sites: func(context.Context) (application.SitesResources, error) {
			return application.SitesResources{Options: beaconr.Options{Scanner: scanner.Options{Roots: []string{sites}}}}, nil
		}, Links: application.ServiceFunc(peers.runLinks), Events: peers.events, UI: ui.ServiceOptions{Dashboard: func() dashboard.Options {
			return dashboard.Options{People: peers.people, Messages: peers.messages, SendMessage: peers.send}
		}}})
		if err != nil {
			t.Fatal(err)
		}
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
		waitMessaging(ctx, t, func() bool { return app.StartupReady() && peers.links.Ready() && peers.events.Ready() })
		return app, peers, server
	}
	alice, a, aliceHTTP := start("Browser operator")
	bob, b, bobHTTP := start("Other real node")
	if err := a.links.ConnectLAN(ctx, b.identity.PeerID().String(), b.links.Addresses()); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string]string{"url": aliceHTTP.URL, "token": alice.OperatorToken(), "peer": b.identity.NostrPublicKey().Hex(), "peerID": b.identity.PeerID().String(), "own": a.identity.NostrPublicKey().Hex(), "otherURL": bobHTTP.URL, "otherToken": bob.OperatorToken()})
	if err != nil {
		t.Fatal(err)
	}
	if err := control.WriteFile("session.tmp", data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := control.Rename("session.tmp", "session.json"); err != nil {
		t.Fatal(err)
	}
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	disconnected := false
	for {
		select {
		case <-ctx.Done():
			t.Fatal("live browser fixture did not request shutdown")
		case <-ticker.C:
			if _, err := control.Stat("stop"); err == nil {
				return
			} else if !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
			if _, err := control.Stat("disconnect"); err == nil && !disconnected {
				if err := bob.Services().Stop("links"); err != nil {
					t.Fatal(err)
				}
				disconnected = true
				if err := control.WriteFile("disconnected", []byte("stopped"), 0600); err != nil {
					t.Fatal(err)
				}
			} else if err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
		}
	}
}
