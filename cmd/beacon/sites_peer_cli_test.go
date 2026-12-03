package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/platform/config"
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
	if sites := cli(0, "unshare", "demo"); len(sites) != 0 {
		t.Fatal("stop grant", sites)
	}
}
