package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	application "github.com/tanzir71/beacon/internal/app"
	"github.com/tanzir71/beacon/internal/shelf"
)

func prepareInstallerShelf(t *testing.T, app pathApplication) (shelf.Summary, map[string][]byte, string) {
	t.Helper()
	source := t.TempDir()
	artifacts := map[string][]byte{
		"beacon_0.1.0_windows_amd64_setup.exe": []byte("inert Windows installer smoke fixture"),
		"beacon_0.1.0_linux_arm64.tar.gz":      []byte("inert Linux archive smoke fixture"),
		"beacon_0.1.0_darwin_arm64.tar.gz":     []byte("inert macOS archive smoke fixture"),
	}
	var checksums strings.Builder
	for name, data := range artifacts {
		if err := os.WriteFile(filepath.Join(source, name), data, 0600); err != nil {
			t.Fatal(err)
		}
		h := sha256.Sum256(data)
		fmt.Fprintf(&checksums, "%x  %s\n", h, name)
	}
	if err := os.WriteFile(filepath.Join(source, "checksums.txt"), []byte(checksums.String()), 0600); err != nil {
		t.Fatal(err)
	}
	api, err := newLocalAPI(app.State)
	if err != nil {
		t.Fatal(err)
	}
	defer api.client.CloseIdleConnections()
	command := func(args ...string) json.RawMessage {
		t.Helper()
		var out, diagnostic bytes.Buffer
		if code := bundleCommandWithInput(t.Context(), append(args, "--state", app.State), nil, &out, &diagnostic); code != 0 {
			t.Fatal(args, code, diagnostic.String())
		}
		return out.Bytes()
	}
	await := func(wire json.RawMessage) application.BundleJobStatus {
		t.Helper()
		var accepted struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(wire, &accepted) != nil || !canonicalDrillJobID(accepted.ID) {
			t.Fatal("shelf admission", string(wire))
		}
		deadline := time.Now().Add(5 * time.Second)
		for {
			var job bundleCommandStatus
			if err := api.get(t.Context(), "/_beacon/api/bundle/jobs/"+accepted.ID, &job); err != nil {
				t.Fatal(err)
			}
			if job.State == "completed" {
				return job.BundleJobStatus
			}
			if job.State == "failed" || time.Now().After(deadline) {
				t.Fatal("shelf job", job)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	archive := filepath.Join(t.TempDir(), "installers.beacon-shelf")
	packed := await(command("shelf", "pack", source, archive, "--version", "0.1.0"))
	if !packed.Result.Saved || packed.Result.Installers != 3 || !shelf.ValidHash(packed.Result.Signer) {
		t.Fatal("shelf pack result", packed)
	}
	imported := await(command("shelf", "import", archive, "--signer", packed.Result.Signer))
	if !imported.Result.Saved || imported.Result.BundleID != packed.Result.BundleID || imported.Result.Installers != 3 {
		t.Fatal("shelf import result", imported)
	}
	var summary shelf.Summary
	if json.Unmarshal(command("shelf", "list"), &summary) != nil || summary.ID != packed.Result.BundleID || len(summary.Files) != 3 {
		t.Fatal("shelf list", summary)
	}
	return summary, artifacts, archive
}

func TestInstallerShelfApplicationSmoke(t *testing.T) {
	app := startPathApplication(t)
	summary, artifacts, archive := prepareInstallerShelf(t, app)
	app.Stop()
	app = startPathApplicationIn(t, filepath.Dir(app.State))
	response, err := http.Get(app.URL + "/_beacon/api/bundle/shelf")
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatal("private shelf metadata escaped operator boundary", response.StatusCode)
	}
	response, err = http.Get(app.URL + "/_beacon/phone/?lang=en")
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if response.StatusCode != 200 || !bytes.Contains(page, []byte(`id="phone-installers"`)) || !bytes.Contains(page, []byte("Get Beacon for another computer")) {
		t.Fatal("Join omitted shelf", response.StatusCode, string(page))
	}
	for name, expected := range artifacts {
		url := app.URL + "/_beacon/phone/installers/" + summary.ID + "/" + name
		if !bytes.Contains(page, []byte(strings.TrimPrefix(url, app.URL))) {
			t.Fatal("Join did not link platform", name)
		}
		response, err := http.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		actual, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		sum := sha256.Sum256(expected)
		if response.StatusCode != 200 || !bytes.Equal(actual, expected) || response.Header.Get("X-Beacon-SHA256") != hex.EncodeToString(sum[:]) {
			t.Fatal("Join installer checksum", name, response.StatusCode)
		}
	}
	// Optional real-browser ownership uses this same verified/restarted app.
	if directory := os.Getenv("BEACON_SHELF_BROWSER_DIRECTORY"); directory != "" {
		// Keep a real shelf job as the current job for dashboard status rendering.
		var out, diagnostic bytes.Buffer
		if code := bundleCommandWithInput(t.Context(), []string{"shelf", "import", archive, "--signer", summary.Signer, "--state", app.State}, nil, &out, &diagnostic); code != 0 {
			t.Fatal(code, diagnostic.String())
		}
		api, err := newLocalAPI(app.State)
		if err != nil {
			t.Fatal(err)
		}
		defer api.client.CloseIdleConnections()
		deadline := time.Now().Add(5 * time.Second)
		for {
			var job bundleCommandStatus
			if err := api.get(t.Context(), "/_beacon/api/bundle/jobs/current", &job); err != nil {
				t.Fatal(err)
			}
			if job.State == "completed" {
				break
			}
			if job.State == "failed" || time.Now().After(deadline) {
				t.Fatal(job)
			}
			time.Sleep(10 * time.Millisecond)
		}
		control, err := os.OpenRoot(directory)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = control.Close() }()
		wire, _ := json.Marshal(app)
		if err := control.WriteFile("session.json", wire, 0600); err != nil {
			t.Fatal(err)
		}
		deadline = time.Now().Add(90 * time.Second)
		for {
			if _, err := control.Stat("stop"); err == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("shelf browser did not request shutdown")
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	var out, diagnostic bytes.Buffer
	if code := bundleCommandWithInput(t.Context(), []string{"shelf", "clear", "--state", app.State}, nil, &out, &diagnostic); code != 0 {
		t.Fatal(code, diagnostic.String())
	}
	api, err := newLocalAPI(app.State)
	if err != nil {
		t.Fatal(err)
	}
	defer api.client.CloseIdleConnections()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var job bundleCommandStatus
		if err := api.get(t.Context(), "/_beacon/api/bundle/jobs/current", &job); err != nil {
			t.Fatal(err)
		}
		if job.State == "completed" {
			break
		}
		if job.State == "failed" || time.Now().After(deadline) {
			t.Fatal("clear shelf", job)
		}
		time.Sleep(10 * time.Millisecond)
	}
	response, err = http.Get(app.URL + "/_beacon/phone/installers/" + summary.ID + "/" + summary.Files[0].Name)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusNotFound {
		t.Fatal("cleared shelf still served", response.StatusCode)
	}
}
