package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/sites/app"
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

func TestNestedInspectionWarningKeepsLanguageAndHealthySites(t *testing.T) {
	directory := t.TempDir()
	bad := filepath.Join(directory, "raw %v {0} বাংলা")
	if err := os.WriteFile(bad, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	healthy := filepath.Join(directory, "healthy")
	if err := os.Mkdir(healthy, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(healthy, "index.html"), []byte("<h1>healthy</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	server, err := New(scanner.Options{Roots: []string{bad, directory}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	for _, language := range []string{"bn", "en", "bn"} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://beacon.test/_beacon/api/status?lang="+language, nil)
		response := httptest.NewRecorder()
		server.Handler().ServeHTTP(response, request)
		var payload struct {
			Warnings []string `json:"warnings"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		want := "configured Apps folder is not a directory"
		if language == "bn" {
			want = "Apps-er folder hisebe deoa path-ti folder noy"
		}
		if len(payload.Warnings) != 1 || !strings.Contains(payload.Warnings[0], want) || !strings.Contains(payload.Warnings[0], "raw %v {0} বাংলা") {
			t.Fatalf("nested inspection copy/data: %#v", payload.Warnings)
		}
	}
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://beacon.test/healthy/", nil)
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "healthy") {
		t.Fatal("a diagnostic failure displaced a healthy site")
	}
}

func TestRegistrationDiagnosticKeepsNestedLanguageAndCause(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing %v {0} বাংলা")
	err := validateNewRegistrations(nil, []string{path})
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("registration flattened its inspection cause: %v", err)
	}
	got := i18n.ErrorText("bn", err)
	if !strings.Contains(got, "Site record kora jayni:") || !strings.Contains(got, "dekha jacche na") || !strings.Contains(got, "missing %v {0} বাংলা") {
		t.Fatalf("registration lost its language/raw path: %q", got)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 0 {
		t.Fatal("a failed registration created site content")
	}
}

func TestHandlerWarningRetainsNestedRuntimeLanguage(t *testing.T) {
	root := t.TempDir()
	site := filepath.Join(root, "php-site")
	if err := os.Mkdir(site, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(site, "index.php"), []byte("<?php echo 'fixture';"), 0o600); err != nil {
		t.Fatal(err)
	}
	cause := i18n.Errorf("runtime.errorStartPHPWorker", 3, os.ErrPermission)
	server, err := NewWithOptions(Options{Scanner: scanner.Options{Roots: []string{root}}, PHPHandler: func(app.App) (http.Handler, error) { return nil, cause }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	scan := server.Scan()
	if len(scan.Apps) != 0 || len(scan.Warnings) != 1 || !errors.Is(scan.Warnings[0], os.ErrPermission) {
		t.Fatalf("handler failure lost isolation/cause: %#v", scan)
	}
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://beacon.test/_beacon/api/status?lang=bn", nil)
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	var payload struct {
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Warnings) != 1 || !strings.Contains(payload.Warnings[0], "Site php-site chalano jacche na") || !strings.Contains(payload.Warnings[0], "PHP worker 3 chalu kora jayni") {
		t.Fatalf("handler warning flattened its nested copy: %#v", payload.Warnings)
	}
}
