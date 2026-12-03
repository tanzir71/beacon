package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/safety"
)

func TestSafetyApplicationWipeSmoke(t *testing.T) {
	app := startPathApplication(t)
	directory := filepath.Dir(app.State)
	api, err := newLocalAPI(app.State)
	if err != nil {
		t.Fatal(err)
	}
	defer api.client.CloseIdleConnections()
	var state safety.Snapshot
	if err := api.get(t.Context(), "/_beacon/api/safety", &state); err != nil || !state.Available || state.State != "ready" {
		t.Fatal("Safety not bound", state, err)
	}
	response, err := http.Get(app.URL + "/_beacon/api/safety")
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatal("Safety metadata was public", response.StatusCode)
	}
	var backup struct {
		Code string `json:"code"`
	}
	if err := api.postJSON(t.Context(), "/_beacon/api/safety/backup", struct{}{}, &backup); err != nil {
		t.Fatal(err)
	}
	restored, err := identity.RestoreCode(filepath.Join(t.TempDir(), "recovered.key"), backup.Code)
	if err != nil || restored.NostrPublicKey().Hex() != state.PublicKey {
		t.Fatal("runtime backup did not recover identity", err)
	}
	backup.Code = ""
	// A second real main must not open the same identity/store, even when its
	// requested listener would have a different free port.
	otherContext, cancelOther := context.WithTimeout(t.Context(), 3*time.Second)
	var otherOut, otherDiagnostic bytes.Buffer
	otherCode := serveCommandContextWithReady(otherContext, []string{"--config", app.Config, "--state", app.State, "--listen", "127.0.0.1:0"}, &otherOut, &otherDiagnostic, "", func(string) { t.Error("second state owner started") }, nil, nil)
	cancelOther()
	if otherCode != 1 {
		t.Fatal("second real main was not refused", otherCode)
	}
	if err := api.postJSONStatus(t.Context(), "/_beacon/api/safety/wipe", map[string]string{"confirmation": "wrong"}, new(json.RawMessage), http.StatusAccepted); err == nil {
		t.Fatal("wrong typed confirmation was accepted")
	}
	if _, err := identity.Load(filepath.Join(directory, "identity.key")); err != nil {
		t.Fatal("rejected wipe changed key", err)
	}
	if err := os.WriteFile(filepath.Join(directory, "keep.txt"), []byte("unrelated file"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(directory, "ca"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"root-key.pem", "leaf-key.pem", "root.pem", "leaf.pem"} {
		if err := os.WriteFile(filepath.Join(directory, "ca", name), []byte("inert managed TLS fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(directory, ".beacon-offline", "cache"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, ".beacon-offline", "cache", "fixture"), []byte("offline fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	var accepted struct {
		ID string `json:"id"`
	}
	if err := api.postJSONStatus(t.Context(), "/_beacon/api/safety/wipe", map[string]string{"confirmation": safety.Confirmation}, &accepted, http.StatusAccepted); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		if err := api.get(t.Context(), "/_beacon/api/safety", &state); err != nil {
			t.Fatal("wipe receipt unavailable", err)
		}
		if state.ID != accepted.ID {
			t.Fatal("wipe invocation changed")
		}
		if state.State == "completed" {
			break
		}
		if state.State == "failed" || time.Now().After(deadline) {
			t.Fatal("wipe did not complete", state)
		}
		time.Sleep(10 * time.Millisecond)
	}
	select {
	case <-app.Finished:
	case <-time.After(5 * time.Second):
		t.Fatal("wipe did not stop the real main owner")
	}
	for _, name := range []string{"identity.key", "contacts.db", "contacts.db-wal", "messages.db", "messages.db-wal", "state.json", "state.json.bak", "ca/root-key.pem", "ca/leaf-key.pem", ".beacon-offline"} {
		if _, err := os.Lstat(filepath.Join(directory, name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("managed data remained or was recreated", name, err)
		}
	}
	for _, name := range []string{"keep.txt", "config.toml"} {
		if _, err := os.Stat(filepath.Join(directory, name)); err != nil {
			t.Fatal("wipe removed unrelated/config data", name, err)
		}
	}
}

func TestManagedStateStartupRefusalSmoke(t *testing.T) {
	directory := t.TempDir()
	configuration := config.Default()
	configuration.Server.RegisteredApps = []string{directory}
	path := filepath.Join(directory, "config.toml")
	if err := config.Save(path, configuration); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(directory, "private", "state.json")
	var out, diagnostic bytes.Buffer
	code := serveCommandContextWithReady(t.Context(), []string{"--config", path, "--state", state, "--listen", "127.0.0.1:0"}, &out, &diagnostic, "", func(string) { t.Error("unsafe state source started") }, nil, nil)
	if code != 1 {
		t.Fatal("unsafe state source was not refused", code)
	}
	if _, err := os.Lstat(filepath.Join(filepath.Dir(state), "identity.key")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unsafe startup created key", err)
	}
}
