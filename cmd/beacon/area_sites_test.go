package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	application "github.com/tanzir71/beacon/internal/app"
	"github.com/tanzir71/beacon/internal/sites/indexer"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	beaconr "github.com/tanzir71/beacon/internal/sites/server"
	"github.com/tanzir71/beacon/internal/sites/supervisor"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

func TestAreaSiteActionsUseLiveRoutesAndCSRF(t *testing.T) {
	t.Parallel()
	restarts, logReads := 0, 0
	site := indexer.Entry{Slug: "notes", Name: "Notes", Status: "ready", Type: "command", URLs: indexer.URLs{Path: "/notes/", Own: "https://example.invalid/never-open"}}
	handler, err := dashboard.NewWithOptions([]indexer.Entry{site}, dashboard.Options{
		RestartApp: func(_ context.Context, slug string) error {
			if slug != "notes" {
				t.Errorf("restart slug = %q", slug)
			}
			restarts++
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/_beacon/api/logs/notes" {
			logReads++
			if r.Method != http.MethodGet {
				t.Errorf("log request = %s", r.Method)
			}
			_ = json.NewEncoder(w).Encode(supervisor.Snapshot{Status: "starting", Logs: "one\ntwo\n"})
			return
		}
		if r.Method == http.MethodPost && (r.Header.Get("Origin") != "http://"+r.Host || r.Header.Get("X-Beacon-CSRF") == "") {
			t.Error("site mutation lost the CSRF/origin boundary")
		}
		handler.ServeHTTP(w, r)
	}))
	defer server.Close()
	statePath := areaTestState(t, server)
	for _, action := range []string{"logs", "restart"} {
		var out, diagnostic bytes.Buffer
		if code := run([]string{"sites", action, "notes", "--state", statePath}, &out, &diagnostic); code != 0 {
			t.Fatalf("%s exit=%d: %s", action, code, &diagnostic)
		}
		if !json.Valid(out.Bytes()) || strings.Contains(out.String(), `"ready"`) {
			t.Fatalf("%s fabricated readiness: %s", action, &out)
		}
		if action == "logs" {
			var got supervisor.Snapshot
			if err := json.Unmarshal(out.Bytes(), &got); err != nil || got.Logs != "one\ntwo\n" || got.Status != "starting" {
				t.Fatalf("stored logs changed: %+v %v", got, err)
			}
		} else if !strings.Contains(out.String(), `"restart_requested":true`) {
			t.Fatalf("restart did not describe the acknowledged request: %s", &out)
		}
	}
	var opened []string
	var out, diagnostic bytes.Buffer
	code := areaCommandWithOpener("sites", []string{"open", "notes", "--state", statePath}, &out, &diagnostic, func(address string) error {
		opened = append(opened, address)
		return nil
	})
	if code != 0 || len(opened) != 1 || opened[0] != server.URL+"/notes/" || !json.Valid(out.Bytes()) {
		t.Fatalf("site open exit=%d addresses=%v stdout=%s stderr=%s", code, opened, &out, &diagnostic)
	}
	if restarts != 1 || logReads != 1 {
		t.Fatalf("restart calls=%d log reads=%d", restarts, logReads)
	}
}

func TestAreaSiteSlugsAreValidatedBeforeReadingState(t *testing.T) {
	t.Parallel()
	for _, action := range []string{"logs", "restart", "open"} {
		for _, slug := range []string{"", "..", "../notes", "notes/other", `%2fnotes`, `notes\child`, "_beacon", "NOTES", strings.Repeat("a", 513)} {
			var out, diagnostic bytes.Buffer
			code := areaCommandWithOpener("sites", []string{action, slug, "--state", filepath.Join(t.TempDir(), "missing.json")}, &out, &diagnostic, func(string) error {
				t.Error("invalid slug reached the browser")
				return nil
			})
			if code != 2 || out.Len() != 0 || !strings.Contains(diagnostic.String(), "slug") {
				t.Fatalf("%s %q exit=%d stdout=%s stderr=%s", action, slug, code, &out, &diagnostic)
			}
		}
	}
}

func TestAreaSiteOpenRejectsStaleOrUnsafeMetadata(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, slug, status, path string }{
		{"starting", "notes", "starting", "/notes/"},
		{"offline", "notes", "crashed", "/notes/"},
		{"missing status", "notes", "", "/notes/"},
		{"wrong identity", "other", "ready", "/notes/"},
		{"external", "notes", "ready", "https://example.invalid/"},
		{"relative authority", "notes", "ready", "//example.invalid/"},
		{"wrong site", "notes", "ready", "/other/"},
		{"operator fragment", "notes", "ready", "/notes/#operator=secret"},
		{"traversal", "notes", "ready", "/notes/../_beacon/"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/_beacon/api/apps/notes" {
					t.Errorf("unexpected request: %s", r.URL)
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"slug": tc.slug, "status": tc.status, "urls": map[string]string{"path": tc.path}})
			}))
			defer server.Close()
			var out, diagnostic bytes.Buffer
			code := areaCommandWithOpener("sites", []string{"open", "notes", "--state", areaTestState(t, server)}, &out, &diagnostic, func(string) error {
				t.Error("unverified site metadata reached the browser")
				return nil
			})
			if code != 1 || out.Len() != 0 || diagnostic.Len() == 0 {
				t.Fatalf("exit=%d stdout=%s stderr=%s", code, &out, &diagnostic)
			}
		})
	}
}

func TestAreaSiteOpenDoesNotClaimSuccessWhenLauncherFails(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `{"slug":"notes","status":"ready","urls":{"path":"/notes/"}}`)
	}))
	defer server.Close()
	var out, diagnostic bytes.Buffer
	code := areaCommandWithOpener("sites", []string{"open", "notes", "--state", areaTestState(t, server)}, &out, &diagnostic, func(string) error {
		return errors.New("launcher unavailable")
	})
	if code != 1 || out.Len() != 0 || !strings.Contains(diagnostic.String(), "launcher unavailable") {
		t.Fatalf("exit=%d stdout=%s stderr=%s", code, &out, &diagnostic)
	}
}

func TestAreaSiteOpenHonorsAConfirmedSeparateOrigin(t *testing.T) {
	t.Parallel()
	siteServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" || r.Header.Get("X-Beacon-Operator") != "" || r.URL.RawQuery != "" {
			t.Error("site navigation changed its origin or received operator credentials")
		}
		_, _ = fmt.Fprint(w, "site with absolute paths")
	}))
	defer siteServer.Close()
	parsed, err := url.Parse(siteServer.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(parsed.Port())
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"slug": "notes", "status": "ready", "port": port, "prefers_own_port": true,
			"urls": map[string]string{"path": "/notes/", "own": siteServer.URL + "/"},
		})
	}))
	defer server.Close()
	var out, diagnostic bytes.Buffer
	code := areaCommandWithOpener("sites", []string{"open", "notes", "--state", areaTestState(t, server)}, &out, &diagnostic, func(address string) error {
		if address != siteServer.URL+"/" {
			return fmt.Errorf("wrong site origin: %s", address)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
		if err != nil {
			return err
		}
		response, err := siteServer.Client().Do(request)
		if err != nil {
			return err
		}
		defer func() { _ = response.Body.Close() }()
		body, err := io.ReadAll(response.Body)
		if err != nil {
			return err
		}
		if string(body) != "site with absolute paths" {
			return fmt.Errorf("wrong content: %s", body)
		}
		return nil
	})
	if code != 0 || !json.Valid(out.Bytes()) {
		t.Fatalf("site origin exit=%d stdout=%s stderr=%s", code, &out, &diagnostic)
	}
}

func TestAreaSiteSeparateOriginsRejectAmbiguousAuthority(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		own  string
		port int
	}{
		{"https://example.invalid/", 17401},
		{"https://127.0.0.1:17401/", 17401},
		{"http://localhost:17401/", 17401},
		{"http://127.0.0.1:17401/", 17402},
		{"http://127.0.0.1:17401/", 0},
		{"http://127.0.0.1:17401/", 65536},
		{"http://user@127.0.0.1:17401/", 17401},
		{"http://127.0.0.1:17401/?operator=test", 17401},
		{"http://127.0.0.1:17401/#operator=test", 17401},
		{"http://127.0.0.1:8123/", 8123},
	} {
		site := cliApp{Slug: "notes", Status: "ready", Port: tc.port, PrefersOwnPort: true}
		site.URLs.Path, site.URLs.Own = "/notes/", tc.own
		address, err := readyLocalSiteAddress("http://127.0.0.1:8123", "notes", site)
		if err == nil || address != "" {
			t.Fatalf("unconfirmed site origin became navigable: %q port=%d", tc.own, tc.port)
		}
	}
}

func TestLocalAPIRejectsOversizedAndAmbiguousJSON(t *testing.T) {
	t.Parallel()
	for _, body := range []string{"null", `{"status":"ready"}{"status":"crashed"}`, `{"status":"ready"}` + strings.Repeat(" ", maximumCLIResponse), strings.Repeat(" ", maximumCLIResponse+1)} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprint(w, body) }))
		api := localAPIForPort(1)
		api.baseURL = server.URL
		var result cliApp
		err := api.get(context.Background(), "/_beacon/api/apps/notes", &result)
		api.client.CloseIdleConnections()
		server.Close()
		if err == nil {
			t.Fatal("invalid or oversized response became a local API fact")
		}
	}
}

func TestAreaSitesOpenThroughRealApplicationRuntime(t *testing.T) {
	root := t.TempDir()
	site := filepath.Join(root, "notes")
	if err := os.Mkdir(site, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(site, "index.html"), []byte("real application site"), 0600); err != nil {
		t.Fatal(err)
	}
	app, err := application.NewRuntime(application.RuntimeOptions{Sites: func(context.Context) (application.SitesResources, error) {
		return application.SitesResources{Options: beaconr.Options{Scanner: scanner.Options{Roots: []string{root}}}}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := app.Close(); err != nil {
			t.Error(err)
		}
	})
	for !app.StartupReady() {
		select {
		case <-ctx.Done():
			t.Fatal("application did not publish its initial site/interface state")
		case <-time.After(time.Millisecond):
		}
	}
	server := httptest.NewServer(app.Handler())
	t.Cleanup(server.Close)
	statePath := areaTestState(t, server)
	opened := 0
	var out, diagnostic bytes.Buffer
	code := areaCommandWithOpener("sites", []string{"open", "notes", "--state", statePath}, &out, &diagnostic, func(address string) error {
		opened++
		if address != server.URL+"/notes/" {
			return fmt.Errorf("unexpected browser destination %q", address)
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
		if err != nil {
			return err
		}
		response, err := server.Client().Do(request)
		if err != nil {
			return err
		}
		defer func() { _ = response.Body.Close() }()
		body, err := io.ReadAll(response.Body)
		if err != nil {
			return err
		}
		if response.StatusCode != http.StatusOK || string(body) != "real application site" {
			return fmt.Errorf("site response = %d %q", response.StatusCode, body)
		}
		return nil
	})
	if code != 0 || opened != 1 {
		t.Fatalf("real site open exit=%d calls=%d stderr=%s", code, opened, &diagnostic)
	}
	// A static site has neither command logs nor a child process to restart.
	for _, action := range []string{"logs", "restart"} {
		out.Reset()
		diagnostic.Reset()
		if code := areaCommand("sites", []string{action, "notes", "--state", statePath}, &out, &diagnostic); code != 1 || out.Len() != 0 {
			t.Fatalf("static site %s falsely succeeded: exit=%d stdout=%s stderr=%s", action, code, &out, &diagnostic)
		}
	}
}
