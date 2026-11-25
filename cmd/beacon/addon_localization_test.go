package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/sites/runtimes"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

func TestAddonAsyncFailureRetainsLanguageThroughRealAPI(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	var downloads atomic.Int32
	download := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		downloads.Add(1)
		close(started)
		<-release
		_, _ = response.Write([]byte("tampered private payload %v {0} বাংলা"))
	}))
	t.Cleanup(download.Close)
	pinned := sha256.Sum256([]byte("pinned fixture bytes"))
	directory := t.TempDir()
	manager, err := runtimes.NewManager(runtimes.ManagerOptions{Context: t.Context(), StateDirectory: directory, Client: download.Client(), Packs: []runtimes.Pack{{
		Name: "php", Version: "raw %v {0} বাংলা", OS: runtime.GOOS, Arch: runtime.GOARCH,
		URL: download.URL, SHA256: hex.EncodeToString(pinned[:]), Format: runtimes.FormatFile, Executable: "php-cgi",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { unblock(); _ = manager.Close() })
	handler, err := dashboard.NewWithOptions(nil, dashboard.Options{Addons: func() []dashboard.AddonStatus { return runtimeAddonStatuses(manager) }})
	if err != nil {
		t.Fatal(err)
	}
	api := httptest.NewServer(handler)
	t.Cleanup(api.Close)
	read := func(language string) dashboard.AddonStatus {
		t.Helper()
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, api.URL+"/_beacon/api/addons", nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Accept-Language", language)
		response, err := api.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()
		var values []dashboard.AddonStatus
		if err := json.NewDecoder(response.Body).Decode(&values); err != nil || response.StatusCode != http.StatusOK || len(values) != 1 {
			t.Fatalf("add-ons status=%d count=%d: %v", response.StatusCode, len(values), err)
		}
		if values[0].Name != "php" || values[0].Version != "raw %v {0} বাংলা" || !values[0].Available || values[0].Installed || values[0].Running || values[0].Connection != "" {
			t.Fatalf("language changed runtime facts: %#v", values[0])
		}
		return values[0]
	}
	if err := manager.ChangeAsync(t.Context(), "php", "install"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("owned download did not begin")
	}
	busy := read("bn-Latn")
	if !busy.Busy || !strings.Contains(busy.Description, "PHP app chalate") {
		t.Fatalf("busy snapshot lost language/state: %#v", busy)
	}
	unblock()
	deadline := time.Now().Add(3 * time.Second)
	for manager.Statuses()[0].Busy && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	for _, language := range []string{"bn-Latn", "en", "bn-Latn"} {
		value := read(language)
		want := "failed SHA-256 verification"
		if language != "en" {
			want = "SHA-256 jachai meleni"
		}
		if value.Busy || !strings.Contains(value.Message, want) || !strings.Contains(value.Message, hex.EncodeToString(pinned[:])) || strings.Contains(value.Message, "tampered private payload") {
			t.Fatalf("terminal diagnostic lost language/integrity data: %#v", value)
		}
	}
	if downloads.Load() != 1 {
		t.Fatalf("language reads repeated the download: %d", downloads.Load())
	}
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 1 || entries[0].Name() != "runtimes" {
		t.Fatalf("unexpected state inventory: %v %v", entries, err)
	}
	files, err := os.ReadDir(filepath.Join(directory, "runtimes"))
	if err != nil || len(files) != 0 {
		t.Fatalf("tampered staging was retained: %v %v", files, err)
	}
}

func TestPreparationWarningKeepsNestedRuntimeDiagnostics(t *testing.T) {
	_, cause := runtimes.NewManager(runtimes.ManagerOptions{})
	if cause == nil {
		t.Fatal("missing state directory unexpectedly accepted")
	}
	values := []i18n.Notice{i18n.ErrorNotice(i18n.Errorf("runtime.errorPrepareOptionalAddons", cause))}
	handler, err := dashboard.NewWithOptions(nil, dashboard.Options{Warnings: values})
	if err != nil {
		t.Fatal(err)
	}
	values[0] = i18n.Notice{} // Handler publication must own the containing collection.
	for _, language := range []string{"bn", "en", "bn"} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://beacon.test/_beacon/api/status?lang="+language, nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		var payload struct {
			Warnings []string `json:"warnings"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		want := "Beacon could not prepare optional add-ons: create add-on manager: state directory is required"
		if language == "bn" {
			want = "Beacon baroti add-on toiri korte pareni: Add-on manager toiri kora jayni: state-er folder dite hobe"
		}
		if len(payload.Warnings) != 1 || payload.Warnings[0] != want {
			t.Fatalf("preparation warning lost nested copy/ownership: %#v", payload.Warnings)
		}
	}
}

func TestAddonStatusRenderingKeepsSourceAndLegacyData(t *testing.T) {
	values := []dashboard.AddonStatus{
		{Name: "other %v {0} বাংলা", Title: "raw title", Description: "English fallback", DescriptionKey: "runtime.descriptionOther", Message: "English diagnostic", Diagnostic: i18n.Errorf("runtime.errorUnknownAddOn", "raw %v {0} বাংলা")},
		{Name: "legacy", Description: "legacy %v {0} বাংলা", Message: "foreign %s {1} বাংলা"},
	}
	handler, err := dashboard.NewWithOptions(nil, dashboard.Options{Addons: func() []dashboard.AddonStatus { return values }})
	if err != nil {
		t.Fatal(err)
	}
	for _, language := range []string{"bn", "en", "bn"} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://beacon.test/_beacon/api/addons?lang="+language, nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		var payload []dashboard.AddonStatus
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if len(payload) != 2 || payload[0].Name != values[0].Name || payload[0].Title != values[0].Title || payload[1].Description != values[1].Description || payload[1].Message != values[1].Message {
			t.Fatalf("rendering changed raw or legacy data: %#v", payload)
		}
		if language == "bn" && (!strings.Contains(payload[0].Description, "baroti file") || !strings.Contains(payload[0].Message, "chena nei")) {
			t.Fatalf("structured copy stayed English: %#v", payload)
		}
		if bytes.Contains(response.Body.Bytes(), []byte(`"Diagnostic"`)) || bytes.Contains(response.Body.Bytes(), []byte(`"DescriptionKey"`)) {
			t.Fatal("API exposed internal language metadata")
		}
	}
	if values[0].Description != "English fallback" || values[0].Message != "English diagnostic" {
		t.Fatal("language rendering mutated the source slice")
	}
}
