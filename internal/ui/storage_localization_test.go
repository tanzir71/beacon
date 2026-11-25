package ui

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/sites/indexer"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

func TestDatabaseAPIKeepsNestedLanguageAndReadOnlyFailure(t *testing.T) {
	directory := t.TempDir()
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	file := "raw %v {0} বাংলা.sqlite"
	if err := root.WriteFile(file, []byte("invalid fixture database"), 0o600); err != nil {
		t.Fatal(err)
	}
	view, err := NewSiteView("", nil)
	if err != nil {
		t.Fatal(err)
	}
	data := indexer.Snapshot{
		Entries:   []indexer.Entry{{Slug: "fixture", Databases: []string{file}}},
		Databases: map[string]map[string]string{"fixture": {file: filepath.Join(directory, file)}},
	}
	if err := view.Publish(data, dashboard.Options{}); err != nil {
		t.Fatal(err)
	}
	for _, language := range []string{"bn", "en", "bn"} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/_beacon/api/databases/fixture?file="+url.QueryEscape(file)+"&lang="+language, nil)
		response := httptest.NewRecorder()
		view.ServeHTTP(response, request)
		want := "list SQLite tables:"
		if language == "bn" {
			want = "SQLite table-er talika pora jayni:"
		}
		if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), want) || !strings.Contains(response.Body.String(), "file is not a database") {
			t.Fatalf("database response lost owned/driver detail: %d %q", response.Code, response.Body.String())
		}
	}
	content, err := root.ReadFile(file)
	if err != nil || string(content) != "invalid fixture database" {
		t.Fatal("database failure repaired the source")
	}
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 1 {
		t.Fatal("database reads created sidecars")
	}
}
