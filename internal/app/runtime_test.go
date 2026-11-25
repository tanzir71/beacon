package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	siteapp "github.com/tanzir71/beacon/internal/sites/app"
	"github.com/tanzir71/beacon/internal/sites/indexer"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	beaconr "github.com/tanzir71/beacon/internal/sites/server"
	"github.com/tanzir71/beacon/internal/ui"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

func TestApplicationRunsIndependentSitesAndInterface(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "notes"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "notes/index.html"), []byte("independent site"), 0o600); err != nil {
		t.Fatal(err)
	}
	var opened, closed atomic.Int64
	runtime, err := NewRuntime(RuntimeOptions{Sites: func(context.Context) (SitesResources, error) {
		opened.Add(1)
		return SitesResources{
			Options: beaconr.Options{Scanner: scanner.Options{Roots: []string{root}}},
			Close:   func() error { closed.Add(1); return nil },
		}, nil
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
	waitFor(t, func() bool {
		return runtime.Ready() && len(runtime.Scan().Apps) == 1 && len(runtimeEntries(t, runtime)) == 1
	})
	if response := runtimeRequest(runtime, "/notes/"); response.Code != http.StatusOK || response.Body.String() != "independent site" {
		t.Fatalf("site = %d %q", response.Code, response.Body.String())
	}
	if err := runtime.Services().Stop("ui"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return runtime.Services().Snapshot()["ui"].State == "stopped" })
	if response := runtimeRequest(runtime, "/notes/"); response.Code != http.StatusOK {
		t.Fatalf("UI stop broke Sites: %d", response.Code)
	}
	if err := runtime.Services().Start("ui"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, runtime.Ready)
	if err := runtime.Services().Stop("sites"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		return runtime.Services().Snapshot()["sites"].State == "stopped" && len(runtimeEntries(t, runtime)) == 0
	})
	if response := runtimeRequest(runtime, "/"); response.Code != http.StatusOK {
		t.Fatalf("Sites stop broke UI: %d", response.Code)
	}
	if response := runtimeRequest(runtime, "/notes/"); response.Code != http.StatusServiceUnavailable {
		t.Fatalf("stopped Sites still claims availability: %d", response.Code)
	}
	if err := runtime.Services().Start("sites"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return len(runtime.Scan().Apps) == 1 && len(runtimeEntries(t, runtime)) == 1 })
	if err := runtime.Close(); err != nil {
		t.Fatal(err)
	}
	if opened.Load() != 2 || closed.Load() != 2 {
		t.Fatalf("resource ownership opened=%d closed=%d", opened.Load(), closed.Load())
	}
}

func TestSitesStopCancelsInflightInvalidationStream(t *testing.T) {
	root := t.TempDir()
	runtime, err := NewRuntime(RuntimeOptions{Sites: func(context.Context) (SitesResources, error) {
		return SitesResources{Options: beaconr.Options{Scanner: scanner.Options{Roots: []string{root}}}}, nil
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
	waitFor(t, func() bool { return runtime.Ready() && runtime.sites.current.Load() != nil })
	httpServer := httptest.NewServer(runtime.Handler())
	defer httpServer.Close()
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, httpServer.URL+"/_beacon/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := httpServer.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	streamDone := make(chan struct{})
	go func() { _, _ = io.Copy(io.Discard, response.Body); close(streamDone) }()
	if err := runtime.Services().Stop("sites"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-streamDone:
	case <-time.After(5 * time.Second):
		t.Fatal("service stop did not cancel its open SSE request")
	}
	waitFor(t, func() bool { return runtime.Services().Snapshot()["sites"].State == "stopped" })
}

func TestSitesSetupFailureDoesNotStopApplication(t *testing.T) {
	var released atomic.Int64
	runtime, err := NewRuntime(RuntimeOptions{Sites: func(context.Context) (SitesResources, error) {
		return SitesResources{Close: func() error { released.Add(1); return nil }}, errors.New("injected Sites setup failure")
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
	waitFor(t, func() bool { return runtime.Ready() && runtime.Services().Snapshot()["sites"].Failures >= 1 })
	if released.Load() == 0 {
		t.Fatal("partial Sites setup was not rolled back")
	}
	if response := runtimeRequest(runtime, "/_beacon/api/services"); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "injected Sites setup failure") {
		t.Fatalf("application status did not report isolated failure: %d %s", response.Code, response.Body.String())
	}
}

func TestApplicationContainsFailureInEachService(t *testing.T) {
	for _, victim := range []string{"sites", "ui", "links", "events"} {
		t.Run(victim, func(t *testing.T) {
			root := t.TempDir()
			for name, file := range map[string]string{"notes": "index.html", "php": "index.php"} {
				if err := os.Mkdir(filepath.Join(root, name), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(root, name, file), []byte("fixture"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var fail atomic.Bool
			crash := make(chan struct{})
			shell := func(name string) Service {
				return ServiceFunc(func(ctx context.Context) error {
					if name == victim {
						select {
						case <-crash:
							if fail.CompareAndSwap(true, false) {
								panic("injected " + name + " failure")
							}
						case <-ctx.Done():
							return nil
						}
					}
					<-ctx.Done()
					return nil
				})
			}
			runtime, err := NewRuntime(RuntimeOptions{
				Backoff: Options{MinBackoff: time.Millisecond, MaxBackoff: 10 * time.Millisecond},
				Links:   shell("links"), Events: shell("events"),
				Sites: func(context.Context) (SitesResources, error) {
					return SitesResources{Options: beaconr.Options{
						Scanner: scanner.Options{Roots: []string{root}},
						PHPHandler: func(siteapp.App) (http.Handler, error) {
							if victim == "sites" && fail.CompareAndSwap(true, false) {
								panic("injected sites failure")
							}
							return http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) { response.WriteHeader(http.StatusOK) }), nil
						},
					}}, nil
				},
				UI: ui.ServiceOptions{Dashboard: func() dashboard.Options {
					if victim == "ui" && fail.CompareAndSwap(true, false) {
						panic("injected ui failure")
					}
					return dashboard.Options{}
				}},
			})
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
			waitFor(t, func() bool { return runtime.Ready() && len(runtime.Scan().Apps) == 2 })
			fail.Store(true)
			switch victim {
			case "sites":
				_ = runtime.Reconcile()
			case "ui":
				runtime.RefreshInterface()
			default:
				close(crash)
			}
			waitFor(t, func() bool {
				status := runtime.Services().Snapshot()[victim]
				return status.Failures == 1 && status.State == "running" && runtime.Ready() && len(runtime.Scan().Apps) == 2
			})
			for name, status := range runtime.Services().Snapshot() {
				if name != victim && (status.Starts != 1 || status.Failures != 0) {
					t.Errorf("%s was affected by %s failure: %#v", name, victim, status)
				}
			}
			if response := runtimeRequest(runtime, "/notes/"); response.Code != http.StatusOK {
				t.Fatalf("site stopped after %s fault: %d", victim, response.Code)
			}
			if response := runtimeRequest(runtime, "/_beacon/api/services"); response.Code != http.StatusOK {
				t.Fatalf("app control plane stopped after %s fault", victim)
			}
		})
	}
}

func TestOperatorMessagesNeverLeakToAnUnpairedLANBrowser(t *testing.T) {
	root := t.TempDir()
	var calls atomic.Int64
	runtime, err := NewRuntime(RuntimeOptions{
		Sites: func(context.Context) (SitesResources, error) {
			return SitesResources{Options: beaconr.Options{Scanner: scanner.Options{Roots: []string{root}}}}, nil
		},
		UI: ui.ServiceOptions{Dashboard: func() dashboard.Options {
			return dashboard.Options{Messages: func(context.Context, string) ([]dashboard.Message, error) {
				calls.Add(1)
				return []dashboard.Message{{Body: "private operator text"}}, nil
			}}
		}},
	})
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
	for _, address := range []string{"192.0.2.10:54000", "[2001:db8::1]:54000", "malformed"} {
		request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://beacon.test/_beacon/api/messages?peer=alice", nil)
		request.RemoteAddr = address
		request.Header.Set("X-Forwarded-For", "127.0.0.1")
		response := httptest.NewRecorder()
		runtime.Handler().ServeHTTP(response, request)
		if response.Code != http.StatusForbidden || strings.Contains(response.Body.String(), "private operator text") {
			t.Fatalf("unpaired %s received operator data: %d %s", address, response.Code, response.Body.String())
		}
	}
	if calls.Load() != 0 {
		t.Fatal("unpaired browser reached the private message store")
	}
	proxyRequest := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://beacon.test/_beacon/api/messages?peer=alice", nil)
	proxyRequest.RemoteAddr = "127.0.0.1:54000"
	proxyRequest.Header.Set("X-Forwarded-For", "192.0.2.10")
	proxyResponse := httptest.NewRecorder()
	runtime.Handler().ServeHTTP(proxyResponse, proxyRequest)
	if proxyResponse.Code != http.StatusForbidden || calls.Load() != 0 {
		t.Fatal("a loopback reverse proxy acquired operator authority")
	}
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://beacon.test/_beacon/api/messages?peer=alice", nil)
	request.RemoteAddr = "127.0.0.1:54000"
	request.Header.Set("X-Beacon-Operator", runtime.OperatorToken())
	response := httptest.NewRecorder()
	runtime.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "private operator text") {
		t.Fatalf("operator cannot read its own messages: %d %s", response.Code, response.Body.String())
	}
	if status := runtimeRequest(runtime, "/_beacon/api/status"); strings.Contains(status.Body.String(), runtime.OperatorToken()) {
		t.Fatal("public HTTP status disclosed the operator capability")
	}
}

func runtimeRequest(runtime *Runtime, path string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	runtime.Handler().ServeHTTP(response, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://beacon.test"+path, nil))
	return response
}

func runtimeEntries(t *testing.T, runtime *Runtime) []indexer.Entry {
	t.Helper()
	response := runtimeRequest(runtime, "/_beacon/api/apps")
	if response.Code != http.StatusOK {
		t.Fatalf("UI apps = %d: %s", response.Code, response.Body.String())
	}
	var entries []indexer.Entry
	if err := json.Unmarshal(response.Body.Bytes(), &entries); err != nil {
		t.Fatal(err)
	}
	return entries
}
