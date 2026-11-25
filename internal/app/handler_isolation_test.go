package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	siteapp "github.com/tanzir71/beacon/internal/sites/app"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	beaconr "github.com/tanzir71/beacon/internal/sites/server"
	"github.com/tanzir71/beacon/internal/sites/supervisor"
)

func TestApplicationContainsCommandLogFailures(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("Node is needed for the real command-site fixture")
	}
	for _, async := range []bool{false, true} {
		t.Run(fmt.Sprintf("async=%t", async), func(t *testing.T) {
			root, logs := t.TempDir(), t.TempDir()
			writeHandlerFixture(t, root, "healthy", "index.html", "healthy")
			for _, name := range []string{"broken-command", "healthy-command"} {
				writeHandlerFixture(t, root, name, "server.js", `require('http').createServer((req, res) => res.end('`+name+`')).listen(Number(process.env.PORT), '127.0.0.1');`)
				writeHandlerFixture(t, root, name, "beacon.json", `{"type":"command","command":"node server.js"}`)
			}
			blockedLog := filepath.Join(logs, "broken-command.log")
			if err := os.Mkdir(blockedLog, 0700); err != nil {
				t.Fatal(err)
			}
			runtime := startHandlerRuntime(t, beaconr.Options{
				Scanner: scanner.Options{Roots: []string{root}}, AsyncCommandStart: async,
				Supervisor: supervisor.Options{LogDirectory: logs},
			})
			assertHandlerSites(t, runtime, "healthy", "healthy-command")
			assertUnavailableHandler(t, runtime, "broken-command", "prepare logs")
			if err := os.Remove(blockedLog); err != nil {
				t.Fatal(err)
			}
			if err := runtime.Reconcile(); err != nil {
				t.Fatal(err)
			}
			assertHandlerSites(t, runtime, "healthy", "healthy-command", "broken-command")
			if result := runtime.Scan(); len(result.Warnings) != 0 {
				t.Fatalf("repaired handler retained stale warnings: %+v", result.Warnings)
			}
		})
	}
}

func TestApplicationContainsReturnedPHPHandlerErrors(t *testing.T) {
	root := t.TempDir()
	writeHandlerFixture(t, root, "healthy", "index.html", "healthy")
	writeHandlerFixture(t, root, "broken-php", "index.php", "<?php never expose this source")
	var fail atomic.Bool
	fail.Store(true)
	runtime := startHandlerRuntime(t, beaconr.Options{
		Scanner: scanner.Options{Roots: []string{root}},
		PHPHandler: func(application siteapp.App) (http.Handler, error) {
			if fail.Load() {
				return http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
					t.Error("a handler returned alongside an error must never be mounted")
				}), errors.New("fixture PHP handler is unavailable")
			}
			return http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
				_, _ = response.Write([]byte(application.Slug))
			}), nil
		},
	})
	assertHandlerSites(t, runtime, "healthy")
	assertUnavailableHandler(t, runtime, "broken-php", "fixture PHP handler is unavailable")
	fail.Store(false)
	if err := runtime.Reconcile(); err != nil {
		t.Fatal(err)
	}
	assertHandlerSites(t, runtime, "healthy", "broken-php")
	// A later ordinary handler failure must withdraw its previous route while
	// healthy sites and newly discovered sites still publish normally.
	fail.Store(true)
	writeHandlerFixture(t, root, "new-site", "index.html", "new-site")
	if err := runtime.Reconcile(); err != nil {
		t.Fatal(err)
	}
	assertHandlerSites(t, runtime, "healthy", "new-site")
	assertUnavailableHandler(t, runtime, "broken-php", "fixture PHP handler is unavailable")
}

func writeHandlerFixture(t *testing.T, root, name, file, content string) {
	t.Helper()
	site := filepath.Join(root, name)
	if err := os.MkdirAll(site, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(site, file), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func startHandlerRuntime(t *testing.T, options beaconr.Options) *Runtime {
	t.Helper()
	runtime, err := NewRuntime(RuntimeOptions{Sites: func(context.Context) (SitesResources, error) {
		return SitesResources{Options: options}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := runtime.Close(); err != nil {
			t.Error(err)
		}
	})
	waitFor(t, runtime.StartupReady)
	return runtime
}

func assertHandlerSites(t *testing.T, runtime *Runtime, want ...string) {
	t.Helper()
	if response := runtimeRequest(runtime, "/healthy/"); response.Code != http.StatusOK {
		t.Fatalf("one handler failure stopped healthy Sites: %d %s, services=%+v", response.Code, response.Body.String(), runtime.Services().Snapshot())
	}
	waitFor(t, func() bool {
		entries := runtimeEntries(t, runtime)
		if len(entries) != len(want) {
			return false
		}
		for _, slug := range want {
			ready := false
			for _, entry := range entries {
				ready = ready || entry.Slug == slug && entry.Status == "ready"
			}
			if !ready {
				return false
			}
			if response := runtimeRequest(runtime, "/"+slug+"/"); response.Code != http.StatusOK || response.Body.String() != slug {
				return false
			}
		}
		return true
	})
	for name, state := range runtime.Services().Snapshot() {
		if state.Failures != 0 || state.Starts != 1 {
			t.Fatalf("ordinary handler error restarted service %s: %+v", name, state)
		}
	}
}

func assertUnavailableHandler(t *testing.T, runtime *Runtime, slug, cause string) {
	t.Helper()
	if response := runtimeRequest(runtime, "/"+slug+"/"); response.Code != http.StatusNotFound {
		t.Fatalf("failed handler retained a route or served source: %d %s", response.Code, response.Body.String())
	}
	result := runtime.Scan()
	if len(result.Warnings) != 1 || result.Warnings[0].Code != "site_handler_unavailable" || filepath.Base(result.Warnings[0].Path) != slug || !strings.Contains(result.Warnings[0].Message, cause) {
		t.Fatalf("handler failure lost its location or cause: %+v", result.Warnings)
	}
	waitFor(t, func() bool {
		response := runtimeRequest(runtime, "/_beacon/api/status")
		return response.Code == http.StatusOK && strings.Contains(response.Body.String(), slug) && strings.Contains(response.Body.String(), cause)
	})
}
