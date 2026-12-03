package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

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
	if sites := cli(0, "unshare", "demo"); len(sites) != 0 {
		t.Fatal("stop grant", sites)
	}
}
