package ui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/sites/indexer"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

func TestUnavailableInterfaceUsesRequestLanguage(t *testing.T) {
	for _, fixture := range []struct {
		handler http.Handler
		want    string
	}{
		{NewService(ServiceOptions{}), "Beacon-er interface ekhon pawa jacche na.\n"},
		{&SiteView{}, "Beacon-er interface prostut hocche.\n"},
	} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/?lang=bn", nil)
		response := httptest.NewRecorder()
		fixture.handler.ServeHTTP(response, request)
		if response.Code != http.StatusServiceUnavailable || response.Body.String() != fixture.want {
			t.Fatalf("unavailable interface stayed English: %d %q", response.Code, response.Body.String())
		}
	}
}

func TestStaticDetectionArgumentsAreOwnedAcrossPublication(t *testing.T) {
	root := t.TempDir()
	site := filepath.Join(root, "static")
	if err := os.Mkdir(site, 0o700); err != nil {
		t.Fatal(err)
	}
	index := "entry %v {0} বাংলা.html"
	if err := os.WriteFile(filepath.Join(site, index), []byte("<h1>fixture</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	manifest, err := json.Marshal(map[string]string{"index": index, "description": "raw user %v {0} বাংলা"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(site, "beacon.json"), manifest, 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := scanner.Scan(scanner.Options{Roots: []string{root}})
	if err != nil {
		t.Fatal(err)
	}
	entries := indexer.Build(result.Apps)
	view, err := NewSiteView("", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := view.Publish(indexer.Snapshot{Entries: entries}, dashboard.Options{}); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || len(entries[0].DetectionCopy.Arguments) != 1 {
		t.Fatal("static detector lost its binding")
	}
	entries[0].DetectionCopy.Arguments[0] = "mutated caller data"
	for _, endpoint := range []string{"/_beacon/api/apps", "/_beacon/api/search?q=static", "/_beacon/api/apps/static"} {
		separator := "?"
		if strings.Contains(endpoint, "?") {
			separator = "&"
		}
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, endpoint+separator+"lang=bn", nil)
		response := httptest.NewRecorder()
		view.ServeHTTP(response, request)
		body := response.Body.String()
		if response.Code != http.StatusOK || !strings.Contains(body, index+" soho static file") || !strings.Contains(body, "raw user %v {0} বাংলা") || strings.Contains(body, "mutated") || strings.Contains(body, "detection_copy") {
			t.Fatalf("request lost owned arguments or changed user data: %s %d %s", endpoint, response.Code, body)
		}
	}
}

func TestDetectionCopySurvivesPublicationAndCacheWithoutWritingSites(t *testing.T) {
	root := t.TempDir()
	site := filepath.Join(root, "raw %v {0} বাংলা")
	if err := os.Mkdir(site, 0o700); err != nil {
		t.Fatal(err)
	}
	content := []byte("web: fixture-command --fixture\n")
	if err := os.WriteFile(filepath.Join(site, "Procfile"), content, 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := scanner.Scan(scanner.Options{Roots: []string{root}})
	if err != nil {
		t.Fatal(err)
	}
	entries := indexer.Build(result.Apps)
	if len(entries) != 1 {
		t.Fatalf("expected one detected fixture: %#v", entries)
	}
	cacheDirectory := t.TempDir()
	cache := filepath.Join(cacheDirectory, "index.json")
	if err := indexer.Save(cache, entries); err != nil {
		t.Fatal(err)
	}
	stored, err := indexer.Load(cache)
	if err != nil {
		t.Fatal(err)
	}
	cacheRoot, err := os.OpenRoot(cacheDirectory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cacheRoot.Close() }()
	siteRoot, err := os.OpenRoot(site)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = siteRoot.Close() }()
	cacheBefore, err := cacheRoot.ReadFile("index.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range [][]indexer.Entry{entries, stored} {
		view, err := NewSiteView("", nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := view.Publish(indexer.Snapshot{Entries: source}, dashboard.Options{}); err != nil {
			t.Fatal(err)
		}
		for _, language := range []string{"bn", "en", "bn"} {
			request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/_beacon/api/apps/"+source[0].Slug+"?lang="+language, nil)
			response := httptest.NewRecorder()
			view.ServeHTTP(response, request)
			var payload indexer.Entry
			if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
				t.Fatal(err)
			}
			want := "Command app from Procfile web entry"
			if language == "bn" {
				want = "Procfile-er web entry theke command app"
			}
			if response.Code != http.StatusOK || payload.Detection != want || payload.Path != site || payload.Type != "command" || strings.Contains(response.Body.String(), "detection_copy") {
				t.Fatalf("detection language/facts: %d %#v", response.Code, payload)
			}
		}
		if source[0].Detection != "Command app from Procfile web entry" {
			t.Fatal("request rendering mutated published source")
		}
	}
	cacheAfter, _ := cacheRoot.ReadFile("index.json")
	unchanged, _ := siteRoot.ReadFile("Procfile")
	files, err := os.ReadDir(site)
	if err != nil || len(files) != 1 || string(unchanged) != string(content) || string(cacheBefore) != string(cacheAfter) {
		t.Fatal("language reads modified the site or saved index")
	}
}
