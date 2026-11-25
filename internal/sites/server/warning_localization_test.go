package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/sites/scanner"
)

func TestScanWarningsKeepLanguageThroughPublication(t *testing.T) {
	root := t.TempDir()
	site := filepath.Join(root, "notes")
	if err := os.Mkdir(site, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(site, "beacon.json"), []byte(`{"future%{0}বাংলা":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	server, err := New(scanner.Options{Roots: []string{root, filepath.Join(root, "missing%{0}বাংলা")}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	for _, path := range []string{"/_beacon/api/status", "/_beacon/api/apps/notes"} {
		for _, language := range []string{"bn-Latn", "en", "bn-Latn"} {
			request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://beacon.test"+path, nil)
			request.Header.Set("Accept-Language", language)
			response := httptest.NewRecorder()
			server.Handler().ServeHTTP(response, request)
			var payload struct {
				Warnings []string `json:"warnings"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil || response.Code != http.StatusOK {
				t.Fatalf("%s: %d %s: %v", path, response.Code, response.Body.String(), err)
			}
			joined := strings.Join(payload.Warnings, "\n")
			want := "Site manifest ignores unknown key"
			if language == "bn-Latn" {
				want = "Site manifest ochena key"
			}
			if !strings.Contains(joined, want) || !strings.Contains(joined, "future%{0}বাংলা") {
				t.Fatalf("%s %s lost copy or raw data: %q", path, language, joined)
			}
			if path == "/_beacon/api/status" && language == "bn-Latn" && !strings.Contains(joined, "Apps folder toiri korun") {
				t.Fatalf("root warning lost language: %q", joined)
			}
		}
	}
}
