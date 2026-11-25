package dashboard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/i18n"
)

func TestInstallationLanguageIsDefaultAndQueryCanOverride(t *testing.T) {
	t.Parallel()
	handler, err := NewWithOptions(nil, Options{Language: "bn-Latn"})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ path, language, heading string }{
		{"/", "bn-Latn", "Ekhon ja pawa jay"},
		{"/?lang=en", "en", "Reachable now"},
	} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://beacon.test"+test.path, nil)
		request.Header.Set("Accept-Language", "en-US")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `lang="`+test.language+`"`) || !strings.Contains(response.Body.String(), test.heading) {
			t.Errorf("%s did not honor installation default/explicit query", test.path)
		}
	}
}

func TestDashboardRendersLocalizedFallbackBeforeJavaScript(t *testing.T) {
	t.Parallel()
	handler, err := New(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		path, accept, language, heading, closeLabel string
	}{
		{"/", "bn-BD,bn;q=0.9,en;q=0.8", "bn-Latn", "Ekhon ja pawa jay", "QR code bondho korun"},
		{"/?lang=en", "bn-BD", "en", "Reachable now", "Close QR code"},
		{"/?lang=bn", "en-US", "bn-Latn", "Ekhon ja pawa jay", "QR code bondho korun"},
	} {
		request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://beacon.test"+test.path, nil)
		request.Header.Set("Accept-Language", test.accept)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		body := response.Body.String()
		for _, required := range []string{`lang="` + test.language + `"`, test.heading, `aria-label="` + test.closeLabel + `"`, `id="beacon-i18n"`} {
			if !strings.Contains(body, required) {
				t.Errorf("%s Accept-Language %q: missing server-rendered %q", test.path, test.accept, required)
			}
		}
		if response.Header().Get("Cache-Control") != "no-store" {
			t.Error("localized dashboard must not be shared from a cache")
		}
	}
}

func TestDashboardLocalizedMutationErrors(t *testing.T) {
	t.Parallel()
	handler, err := New(nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "http://beacon.test/_beacon/api/rescan", nil)
	request.Header.Set("Accept-Language", "bn-Latn")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "Dashboard refresh kore abar cheshta korun.") {
		t.Fatalf("Banglish mutation error = %d %q", response.Code, response.Body.String())
	}
}

func TestInitialDashboardBudgetIncludesLocalizedCatalogAndFonts(t *testing.T) {
	t.Parallel()
	handler, err := New(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, locale := range []string{"en", "bn"} {
		total := 0
		// Include both fonts even when a particular first view does not use codes.
		for _, path := range []string{"/?lang=" + locale, "/_beacon/app.js", "/_beacon/app.css", "/_beacon/anek-latin.woff2", "/_beacon/jetbrains-mono.woff2", "/_beacon/beam.svg"} {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://beacon.test"+path, nil))
			if response.Code != http.StatusOK {
				t.Fatalf("%s: %d", path, response.Code)
			}
			total += response.Body.Len()
		}
		if total >= 100_000 {
			t.Fatalf("%s complete first-load assets including catalog and fonts = %d bytes, must stay below 100000", locale, total)
		}
		t.Logf("%s first-load assets: %d/100000 bytes", locale, total)
	}
}

func TestDashboardHelpUsesTheSelectedLanguage(t *testing.T) {
	t.Parallel()
	handler, err := New(nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://beacon.test/_beacon/help/dhcp-reservation?lang=bn", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	for _, required := range []string{`lang="bn-Latn"`, "Router shadharonoto", "Beacon-e fire jan", `href="/?lang=bn"`} {
		if !strings.Contains(response.Body.String(), required) {
			t.Errorf("Banglish network help lacks %q", required)
		}
	}
}

func TestDashboardTemplatesAndScriptsUseCatalogCopy(t *testing.T) {
	t.Parallel()
	actions := regexp.MustCompile(`(?s)\{\{.*?\}\}`)
	textNodes := regexp.MustCompile(`>[^<]+<`)
	letters := regexp.MustCompile(`[A-Za-z]`)
	for _, name := range []string{"source/index.html", "source/dhcp.html"} {
		data, err := os.ReadFile(name) // #nosec G304 -- fixed repository template inputs.
		if err != nil {
			t.Fatal(err)
		}
		for _, node := range textNodes.FindAll(actions.ReplaceAll(data, nil), -1) {
			if letters.Match(node) {
				t.Errorf("%s has copy outside the shared tables: %s", name, node)
			}
		}
	}
	styles, err := os.ReadFile("source/app.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, content := range regexp.MustCompile(`content\s*:\s*["']([^"']+)["']`).FindAllSubmatch(styles, -1) {
		if letters.Match(content[1]) {
			t.Errorf("CSS injects copy outside the shared tables: %s", content[1])
		}
	}
	table := i18n.Table("en")
	for _, name := range []string{"source/app.js", "source/chat.js", "source/sites.js"} {
		data, err := os.ReadFile(name) // #nosec G304 -- fixed repository script inputs.
		if err != nil {
			t.Fatal(err)
		}
		for _, call := range regexp.MustCompile(`text\('([A-Za-z0-9_-]+)'`).FindAllSubmatch(data, -1) {
			if _, ok := table[string(call[1])]; !ok {
				t.Errorf("%s references missing catalog key %s", name, call[1])
			}
		}
	}
}
