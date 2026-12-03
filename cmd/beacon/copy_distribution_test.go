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

func copyCommand(t *testing.T, state string, target any, args ...string) {
	t.Helper()
	var output, diagnostic bytes.Buffer
	if code := areaCommand("sites", append(args, "--state", state), &output, &diagnostic); code != 0 {
		t.Fatal(args, code, diagnostic.String())
	}
	if err := json.Unmarshal(output.Bytes(), target); err != nil {
		t.Fatal(err, output.String())
	}
}
func waitCompleteCopy(t *testing.T, api *localAPI, job string) snapshot.SavedSite {
	t.Helper()
	deadline := time.Now().Add(12 * time.Second)
	for {
		var state snapshot.KeptState
		if err := api.get(t.Context(), "/_beacon/api/sites/peers/saved", &state); err != nil {
			t.Fatal(err)
		}
		if state.Job != nil && state.Job.ID == job {
			if state.Job.State == "failed" || state.Job.State == "canceled" {
				t.Fatal("copy transfer failed", state)
			}
			if state.Job.State == "completed" {
				for _, copy := range state.Sites {
					if copy.ID == state.Job.CopyID && copy.Complete {
						return copy
					}
				}
				t.Fatal("completed job lacked a verified copy", state)
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("copy transfer did not finish", state)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func startCopyDistribution(t *testing.T) (keeper, receiver pathApplication, sourceKey, keeperKey string, copy snapshot.SavedSite) {
	t.Helper()
	root := t.TempDir()
	folder := filepath.Join(root, "distribution-demo")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	content := `<!doctype html><html><head><meta charset="utf-8"><title>Saved distribution demo</title></head><body><h1>Saved distribution demo</h1><p>Original publisher is offline.</p><script>window.savedDistributionLoaded=true</script></body></html>`
	if err := os.WriteFile(filepath.Join(folder, "index.html"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	source := startPathApplicationConfigured(t, t.TempDir(), func(c *config.Config) { c.Server.AppsRoots = []string{root} })
	keeper = startPathApplication(t)
	receiver = startPathApplication(t)
	sourceKey = acceptPeerSiteContacts(t, keeper, source)
	keeperKey = acceptPeerSiteContacts(t, receiver, keeper)
	var shared any
	copyCommand(t, source.State, &shared, "share", "distribution-demo", "--confirm", "peers")
	var job snapshot.KeepJob
	copyCommand(t, keeper.State, &job, "keep", "distribution-demo", "--peer", sourceKey)
	api, err := newLocalAPI(keeper.State)
	if err != nil {
		t.Fatal(err)
	}
	defer api.client.CloseIdleConnections()
	copy = waitCompleteCopy(t, api, job.ID)
	source.Stop()
	return
}

func TestSavedCopyDistributionApplicationSmoke(t *testing.T) {
	keeper, receiver, sourceKey, keeperKey, copy := startCopyDistribution(t)
	var offers snapshot.Offers
	copyCommand(t, receiver.State, &offers, "remote-copies", "--peer", keeperKey)
	if len(offers.Copies) != 0 {
		t.Fatal("keeping implicitly published saved bytes", offers)
	}
	var rejected, diagnostic bytes.Buffer
	if code := areaCommand("sites", []string{"share-copy", copy.ID, "--state", keeper.State}, &rejected, &diagnostic); code != 2 {
		t.Fatal("CLI shared copy without confirmation", code)
	}
	var offer snapshot.Offer
	copyCommand(t, keeper.State, &offer, "share-copy", copy.ID, "--confirm", "peers")
	if offer.ID != copy.ID || offer.Signer != sourceKey || offer.Signer == keeperKey || offer.AsOf != copy.AsOf {
		t.Fatal("keeper rewrote original publisher evidence", offer, copy)
	}
	copyCommand(t, receiver.State, &offers, "remote-copies", "--peer", keeperKey)
	if len(offers.Copies) != 1 || offers.Copies[0] != offer {
		t.Fatal("saved offer did not cross native contact boundary", offers)
	}
	var job snapshot.KeepJob
	copyCommand(t, receiver.State, &job, "keep-copy", copy.ID, "--peer", keeperKey)
	if job.Peer != sourceKey || job.Provider != keeperKey || job.CopyID != copy.ID {
		t.Fatal("provider and signer were conflated", job)
	}
	api, err := newLocalAPI(receiver.State)
	if err != nil {
		t.Fatal(err)
	}
	defer api.client.CloseIdleConnections()
	received := waitCompleteCopy(t, api, job.ID)
	if received != copy {
		t.Fatal("forwarded copy changed signed identity", received, copy)
	}
	var contacts struct {
		Contacts []struct {
			PublicKey string `json:"public_key"`
		} `json:"contacts"`
	}
	if err := api.get(t.Context(), "/_beacon/api/contacts", &contacts); err != nil {
		t.Fatal(err)
	}
	if len(contacts.Contacts) != 1 || contacts.Contacts[0].PublicKey != keeperKey {
		t.Fatal("copy transfer added the original signer as a contact", contacts)
	}
	var site peerhttp.RemoteSite
	if err := api.postJSON(t.Context(), "/_beacon/api/sites/peers/open-copy", map[string]string{"peer": sourceKey, "slug": copy.Slug}, &site); err != nil {
		t.Fatal(err)
	}
	if site.Live || !site.Saved || site.SavedID != copy.ID || site.SavedAt != copy.AsOf || validatePeerLauncher(site, sourceKey, copy.Slug) != nil {
		t.Fatal("forwarded copy lacked saved evidence", site)
	}
	for _, target := range []string{site.LauncherURL, site.GatewayURL} {
		response, err := http.Get(target)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if target == site.LauncherURL {
			if !bytes.Contains(body, []byte("Saved copy")) || !bytes.Contains(body, []byte("as of:")) || bytes.Contains(body, []byte("Live site")) {
				t.Fatal("missing saved/as-of label", string(body))
			}
		} else if !bytes.Contains(body, []byte("Original publisher is offline.")) || response.Header.Get("X-Beacon-Saved-Copy") != copy.ID || response.Header.Get("Content-Security-Policy") != peerhttp.Sandbox {
			t.Fatal("wrong offline document or sandbox", response.Header, string(body))
		}
	}
	var stopped any
	copyCommand(t, keeper.State, &stopped, "unshare-copy", copy.ID)
	copyCommand(t, receiver.State, &offers, "remote-copies", "--peer", keeperKey)
	if len(offers.Copies) != 0 {
		t.Fatal("stopped redistribution remained advertised", offers)
	}
	var newOffer snapshot.Offer
	copyCommand(t, keeper.State, &newOffer, "share-copy", copy.ID, "--confirm", "peers")
	if newOffer.Nonce == offer.Nonce {
		t.Fatal("re-share revived old session capability")
	}
	keeper.Stop()
	keeper = startPathApplicationIn(t, filepath.Dir(keeper.State))
	copyCommand(t, keeper.State, &offers, "shared-copies")
	if len(offers.Copies) != 0 {
		t.Fatal("redistribution grant survived restart", offers)
	}
	var retained snapshot.KeptState
	copyCommand(t, receiver.State, &retained, "copies")
	if len(retained.Sites) != 1 || retained.Sites[0] != copy {
		t.Fatal("stopping source distribution recalled a retained copy", retained)
	}
}

func TestSavedCopyDistributionBrowserFixture(t *testing.T) {
	directory := os.Getenv("BEACON_COPY_DISTRIBUTION_BROWSER_DIRECTORY")
	if directory == "" {
		t.Skip("requires owned browser coordination")
	}
	control, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer control.Close()
	keeper, receiver, sourceKey, keeperKey, copy := startCopyDistribution(t)
	wire, err := json.Marshal(map[string]any{"keeper": keeper, "receiver": receiver, "source_key": sourceKey, "keeper_key": keeperKey, "copy": copy})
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
			t.Fatal("saved distribution browser did not finish")
		case <-ticker.C:
			if _, err := control.Stat("stop"); err == nil {
				return
			}
		}
	}
}
