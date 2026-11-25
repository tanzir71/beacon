package dashboard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestRootHomeIsTheDefaultApplicationArea(t *testing.T) {
	t.Parallel()
	handler, err := New(nil)
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://beacon.test/", nil))
	body := response.Body.String()
	for _, marker := range []string{
		`class="app-rail"`, `aria-label="Application"`, `href="#home" aria-current="page"`,
		`id="area-home"`, `id="home-sites"`, `On this computer`, `Reachable now`,
		`id="home-network"`, `id="home-network-peers"`, `On this network`, `class="home-sidebar"`,
		`id="area-sites" hidden`, `id="area-messages" hidden`, `id="area-people" hidden`,
		`id="area-network" hidden`, `id="area-safety" hidden`, `id="folder-dialog"`,
		`id="theme-toggle"`, `id="language-toggle"`,
	} {
		if !strings.Contains(body, marker) {
			t.Errorf("application shell missing %q", marker)
		}
	}
	for _, obsolete := range []string{"Your local launchpad", "What do you want to open?", "Drop in your first app"} {
		if strings.Contains(body, obsolete) {
			t.Errorf("root still presents the obsolete launchpad: %q", obsolete)
		}
	}
	tree, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var sites strings.Builder
	var visit func(*html.Node)
	visit = func(node *html.Node) {
		for _, attribute := range node.Attr {
			if attribute.Key == "id" && attribute.Val == "area-sites" {
				if err := html.Render(&sites, node); err != nil {
					t.Fatal(err)
				}
				return
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(tree)
	for _, control := range []string{`id="sharing-toggle"`, `id="addons-toggle"`, `id="app-grid"`, `id="hidden-apps-toggle"`} {
		if !strings.Contains(sites.String(), control) {
			t.Errorf("hosting control %s is not inside Sites", control)
		}
	}
}

func TestShellStatesUnimplementedProtocolsHonestly(t *testing.T) {
	t.Parallel()
	script, _ := reviewedAsset("assets/app.js")
	for _, marker := range []string{
		"JSON.parse", "i18n/", "renderHomeSites", "item.hidden", "item.status",
		"not implemented", "No messages can be sent or received",
		"switchArea", "hashchange", "beacon.lang", "beacon.theme",
	} {
		if !strings.Contains(string(script), marker) {
			t.Errorf("shell is missing honest state/navigation/localization marker %q", marker)
		}
	}
	page, err := RenderIndex("en", "", "auto")
	if err != nil || !strings.Contains(string(page), `data-i18n="reachUnknown">Reach is not measured</h2>`) {
		t.Errorf("Home lost its honest reach heading: %v", err)
	}
	styles, _ := assets.ReadFile("assets/app.css")
	for _, forbidden := range []string{"gradient(", "box-shadow:", "font-style: italic"} {
		if strings.Contains(string(styles), forbidden) {
			t.Errorf("shell violates flat design: %s", forbidden)
		}
	}
}

func TestShellFontLicenseAndMarkAreServedLocally(t *testing.T) {
	t.Parallel()
	handler, err := New(nil)
	if err != nil {
		t.Fatal(err)
	}
	for path, contentType := range map[string]string{
		"anek-latin.woff2":       "font/woff2",
		"OFL-Anek-Latin.txt":     "text/plain; charset=utf-8",
		"jetbrains-mono.woff2":   "font/woff2",
		"OFL-JetBrains-Mono.txt": "text/plain; charset=utf-8",
		"beam.svg":               "image/svg+xml",
	} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequestWithContext(context.Background(), method, "http://beacon.test/_beacon/"+path, nil))
			if response.Code != http.StatusOK || response.Header().Get("Content-Type") != contentType || response.Header().Get("Content-Length") == "0" {
				t.Errorf("%s %s: status %d, headers %v", method, path, response.Code, response.Header())
			}
			if method == http.MethodHead && response.Body.Len() != 0 {
				t.Errorf("HEAD %s returned a body", path)
			}
			if response.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("%s has no MIME sniffing protection", path)
			}
		}
	}
}
