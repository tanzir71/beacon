package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/platform/access"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/platform/state"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

const areaTestPeer = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func areaTestState(t *testing.T, server *httptest.Server) string {
	t.Helper()
	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(parsed.Port())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "state.json")
	if err := state.Save(path, state.State{HTTPPort: port}); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAreaLiveLists(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		area, action, path, body string
		args                     []string
	}{
		{"sites", "list", "/_beacon/api/apps", `[{"slug":"live-site","status":"ready"}]`, nil},
		{"people", "list", "/_beacon/api/people", `{"available":true,"people":[{"name":"Ada","reachable":false}],"identity":{"public_key":"own"}}`, nil},
		{"people", "identity", "/_beacon/api/people", `{"available":true,"people":[],"identity":{"public_key":"own","peer_id":"peer","name":"Owner"}}`, nil},
		{"messages", "list", "/_beacon/api/messages", `{"messages":[{"id":"stored","status":"queued","path":""}]}`, []string{"--peer", areaTestPeer}},
		{"network", "status", "/_beacon/api/services", `{"sites":{"state":"failed","error":"real failure"}}`, nil},
	} {
		t.Run(tc.area+"/"+tc.action, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if tc.area == "people" && tc.action == "list" && r.URL.Path == "/_beacon/api/contacts" && r.Method == http.MethodGet {
					_, _ = fmt.Fprint(w, `{"contacts":[{"public_key":"saved","verified":false}]}`)
					return
				}
				if r.Method != http.MethodGet || r.URL.Path != tc.path {
					t.Errorf("request = %s %s", r.Method, r.URL)
				}
				if tc.area == "messages" && r.URL.Query().Get("peer") != areaTestPeer {
					t.Errorf("peer = %q", r.URL.Query().Get("peer"))
				}
				_, _ = fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			args := append([]string{"--state", areaTestState(t, server), tc.action}, tc.args...)
			var out, diagnostic bytes.Buffer
			if code := areaCommand(tc.area, args, &out, &diagnostic); code != 0 {
				t.Fatalf("exit=%d: %s", code, &diagnostic)
			}
			var got, want any
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(tc.body), &want); err != nil {
				t.Fatal(err)
			}
			if tc.action == "identity" {
				want = want.(map[string]any)["identity"]
			}
			wantCalls := 1
			if tc.area == "people" && tc.action == "list" {
				want.(map[string]any)["contacts"] = []any{map[string]any{"public_key": "saved", "verified": false}}
				wantCalls = 2
			}
			gotJSON, _ := json.Marshal(got)
			wantJSON, _ := json.Marshal(want)
			if !bytes.Equal(gotJSON, wantJSON) || calls != wantCalls || diagnostic.Len() != 0 {
				t.Fatalf("got=%s want=%s calls=%d stderr=%s", gotJSON, wantJSON, calls, &diagnostic)
			}
		})
	}
}

func TestAreaMutationsUseRealSecurityBoundary(t *testing.T) {
	t.Parallel()
	rescanCalls, sendCalls, tokenCalls := 0, 0, 0
	handler, err := dashboard.NewWithOptions(nil, dashboard.Options{
		Rescan: func() error { rescanCalls++; return nil },
		SendMessage: func(_ context.Context, recipient, body string) (dashboard.Message, error) {
			sendCalls++
			if recipient != areaTestPeer || body != "line one\n\"literal\" & text" {
				t.Errorf("payload = %q %q", recipient, body)
			}
			return dashboard.Message{ID: "server-event", To: recipient, Body: body, Status: "queued", Path: ""}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	wrapped := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/_beacon/api/status" {
			tokenCalls++
			if r.Method != http.MethodGet {
				t.Errorf("status method = %s", r.Method)
			}
		} else {
			if r.Method != http.MethodPost || r.Header.Get("Origin") != "http://"+r.Host || r.Header.Get("X-Beacon-CSRF") == "" || r.Header.Get("Content-Type") != "application/json" {
				t.Errorf("mutation method=%s headers=%v", r.Method, r.Header)
			}
		}
		handler.ServeHTTP(w, r)
	})
	// The regular enabled PIN gate permits own-loopback requests without a bypass.
	gate, err := access.New(wrapped, true, strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(gate)
	defer server.Close()
	statePath := areaTestState(t, server)
	for _, tc := range []struct {
		area string
		args []string
		want string
	}{
		{"sites", []string{"rescan"}, `"rescanned":true`},
		{"messages", []string{"send", "--to", areaTestPeer, "--body", "line one\n\"literal\" & text"}, `"id":"server-event"`},
	} {
		var out, diagnostic bytes.Buffer
		if code := areaCommand(tc.area, append(tc.args, "--state", statePath), &out, &diagnostic); code != 0 {
			t.Fatalf("%s exit=%d: %s", tc.area, code, &diagnostic)
		}
		if !strings.Contains(out.String(), tc.want) || strings.Contains(out.String(), "delivered") {
			t.Fatalf("unexpected result: %s", &out)
		}
	}
	if tokenCalls != 2 || rescanCalls != 1 || sendCalls != 1 {
		t.Fatalf("token=%d rescan=%d send=%d", tokenCalls, rescanCalls, sendCalls)
	}
}

func TestAreaMessageUTF8BodyLimitBeforeLocalAPI(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		code       int
	}{
		{"ascii boundary", strings.Repeat("x", 4096), 0},
		{"three byte boundary", strings.Repeat("€", 1365) + "a", 0},
		{"four byte boundary", strings.Repeat("😀", 1024), 0},
		{"escaped boundary", strings.Repeat("\x01", 4096), 0},
		{"ascii overflow", strings.Repeat("x", 4097), 2},
		{"three byte overflow", strings.Repeat("€", 1365) + "ab", 2},
		{"four byte overflow", strings.Repeat("😀", 1024) + "a", 2},
		{"invalid utf8", string([]byte{0xff}), 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			h, err := dashboard.NewWithOptions(nil, dashboard.Options{SendMessage: func(_ context.Context, recipient, body string) (dashboard.Message, error) {
				if recipient != areaTestPeer || body != tc.body {
					t.Error("CLI changed the submitted recipient or UTF-8 body")
				}
				return dashboard.Message{ID: "queued-boundary", To: recipient, Body: body, Status: "queued"}, nil
			}})
			if err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				h.ServeHTTP(w, r)
			}))
			defer server.Close()
			var out, diagnostic bytes.Buffer
			code := areaCommand("messages", []string{"send", "--to", areaTestPeer, "--body", tc.body, "--state", areaTestState(t, server)}, &out, &diagnostic)
			if code != tc.code {
				t.Fatalf("exit=%d want=%d: %s", code, tc.code, &diagnostic)
			}
			if tc.code == 0 {
				var stored dashboard.Message
				if err := json.Unmarshal(out.Bytes(), &stored); err != nil || stored.Body != tc.body || stored.Status != "queued" || calls != 2 {
					t.Fatalf("valid boundary did not round-trip: calls=%d err=%v", calls, err)
				}
			} else if calls != 0 || out.Len() != 0 || !strings.Contains(diagnostic.String(), "4096") {
				t.Fatalf("invalid input reached the API or lost its limit diagnostic: calls=%d stderr=%s", calls, &diagnostic)
			}
		})
	}
}

func TestAreaSiteReferencesLeaveFolderAndOtherConfigUnchanged(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	marker := filepath.Join(folder, "index.html")
	if err := os.WriteFile(marker, []byte("original site content"), 0o600); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(t.TempDir(), "config.toml")
	original := config.Default()
	original.Server.AppsRoots = []string{folder}
	original.Dashboard.Title = "Keep this title"
	if err := config.Save(configPath, original); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"add", "add", "remove"} {
		var out, diagnostic bytes.Buffer
		if code := areaCommand("sites", []string{action, folder, "--config=" + configPath}, &out, &diagnostic); code != 0 {
			t.Fatalf("%s exit=%d: %s", action, code, &diagnostic)
		}
		loaded, err := config.Load(configPath)
		if err != nil {
			t.Fatal(err)
		}
		wantRegistrations := 1
		if action == "remove" {
			wantRegistrations = 0
		}
		if len(loaded.Server.RegisteredApps) != wantRegistrations || loaded.Dashboard.Title != original.Dashboard.Title || len(loaded.Server.AppsRoots) != 1 || loaded.Server.AppsRoots[0] != folder {
			t.Fatalf("unexpected config after %s: %+v", action, loaded)
		}
		entries, err := os.ReadDir(folder)
		if err != nil || len(entries) != 1 || entries[0].Name() != "index.html" {
			t.Fatalf("site folder changed: %v %v", entries, err)
		}
		// #nosec G304 -- marker is a fixed fixture filename under t.TempDir, not user input.
		body, err := os.ReadFile(marker)
		if err != nil || string(body) != "original site content" {
			t.Fatalf("site content changed: %q %v", body, err)
		}
	}
	// #nosec G304 -- configPath is a fixed fixture filename under t.TempDir, not user input.
	before, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	var out, diagnostic bytes.Buffer
	if code := areaCommand("sites", []string{"remove", folder, "--config", configPath}, &out, &diagnostic); code == 0 {
		t.Fatal("unregistered folder reported removed")
	}
	// #nosec G304 -- read the same test-owned temporary configuration after the command.
	after, err := os.ReadFile(configPath)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("failed removal changed configuration")
	}
}

func TestAreaFailuresDoNotReportSuccess(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, area, response string
		args                 []string
		status, tokenStatus  int
		token                string
	}{
		{"people unavailable", "people", "backend offline", []string{"list"}, 503, 200, "token"},
		{"identity unavailable", "people", `{"available":false}`, []string{"identity"}, 200, 200, "token"},
		{"identity absent", "people", `{"available":true}`, []string{"identity"}, 200, 200, "token"},
		{"messages unavailable", "messages", "offline", []string{"list", "--peer", areaTestPeer}, 503, 200, "token"},
		{"send unavailable", "messages", "offline", []string{"send", "--to", areaTestPeer, "--body", "hello"}, 503, 200, "token"},
		{"send forbidden", "messages", "forbidden", []string{"send", "--to", areaTestPeer, "--body", "hello"}, 403, 200, "token"},
		{"send missing token", "messages", `{}`, []string{"send", "--to", areaTestPeer, "--body", "hello"}, 202, 200, ""},
		{"status unavailable", "messages", `{}`, []string{"send", "--to", areaTestPeer, "--body", "hello"}, 202, 503, "token"},
		{"invalid acceptance", "messages", `not json`, []string{"send", "--to", areaTestPeer, "--body", "hello"}, 202, 200, "token"},
		{"empty acceptance", "messages", ``, []string{"send", "--to", areaTestPeer, "--body", "hello"}, 202, 200, "token"},
		{"wrong acceptance status", "messages", `{"status":"queued"}`, []string{"send", "--to", areaTestPeer, "--body", "hello"}, 200, 200, "token"},
		{"rescan unavailable", "sites", "offline", []string{"rescan"}, 503, 200, "token"},
		{"restart forbidden", "sites", "forbidden", []string{"restart", "notes"}, 403, 200, "token"},
		{"restart unavailable", "sites", "offline", []string{"restart", "notes"}, 503, 200, "token"},
		{"logs unavailable", "sites", "offline", []string{"logs", "notes"}, 503, 200, "token"},
		{"logs absent", "sites", "null", []string{"logs", "notes"}, 200, 200, "token"},
		{"logs invalid snapshot", "sites", `{}`, []string{"logs", "notes"}, 200, 200, "token"},
		{"bad live JSON", "sites", `<html>not API</html>`, []string{"list"}, 200, 200, "token"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mutations := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/_beacon/api/status" {
					w.WriteHeader(tc.tokenStatus)
					_ = json.NewEncoder(w).Encode(map[string]string{"csrf_token": tc.token})
					return
				}
				if r.Method == http.MethodPost {
					mutations++
				}
				w.WriteHeader(tc.status)
				_, _ = fmt.Fprint(w, tc.response)
			}))
			defer server.Close()
			var out, diagnostic bytes.Buffer
			code := areaCommand(tc.area, append(tc.args, "--state", areaTestState(t, server)), &out, &diagnostic)
			if code == 0 || out.Len() != 0 || diagnostic.Len() == 0 {
				t.Fatalf("exit=%d stdout=%s stderr=%s", code, &out, &diagnostic)
			}
			if (tc.status == 503 || tc.tokenStatus == 503) && !strings.Contains(strings.ToLower(diagnostic.String()), "unavailable") {
				t.Fatalf("503 was not explicit: %s", &diagnostic)
			}
			if (tc.token == "" || tc.tokenStatus != 200) && mutations != 0 {
				t.Fatal("mutation attempted without a valid token response")
			}
		})
	}
}

func TestAreaNeverFollowsRedirects(t *testing.T) {
	t.Parallel()
	var externalCalls atomic.Int32
	external := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { externalCalls.Add(1) }))
	defer external.Close()
	for _, target := range []string{external.URL, "https://example.invalid/should-never-resolve"} {
		for _, mode := range []string{"get", "csrf", "post"} {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if mode == "post" && r.URL.Path == "/_beacon/api/status" {
					_, _ = fmt.Fprint(w, `{"csrf_token":"valid"}`)
					return
				}
				http.Redirect(w, r, target, http.StatusTemporaryRedirect)
			}))
			area, args := "sites", []string{"list"}
			if mode != "get" {
				area, args = "messages", []string{"send", "--to", areaTestPeer, "--body", "private"}
			}
			var out, diagnostic bytes.Buffer
			code := areaCommand(area, append(args, "--state", areaTestState(t, server)), &out, &diagnostic)
			server.Close()
			if code == 0 || out.Len() != 0 || !strings.Contains(diagnostic.String(), "307") {
				t.Fatalf("redirect %s %s: exit=%d stdout=%s stderr=%s", mode, target, code, &out, &diagnostic)
			}
		}
	}
	if externalCalls.Load() != 0 {
		t.Fatal("redirect escaped the persisted loopback root")
	}
}

func TestAreaTrailingOptionRequiresValue(t *testing.T) {
	t.Parallel()
	for _, option := range []string{"--state", "--config", "--peer", "--to", "--body"} {
		t.Run(option, func(t *testing.T) {
			for _, arguments := range [][]string{{option}, {"list", option}} {
				var out, diagnostic bytes.Buffer
				code := areaCommand("sites", arguments, &out, &diagnostic)
				if code != 2 || out.Len() != 0 || !strings.Contains(diagnostic.String(), option+" needs a value") {
					t.Fatalf("arguments=%v exit=%d stdout=%s stderr=%s", arguments, code, &out, &diagnostic)
				}
			}
		})
	}
}

func TestAreaInvalidInputsAndState(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		area string
		args []string
	}{
		{"bundle", []string{"list"}}, {"sites", nil}, {"sites", []string{"publish"}},
		{"sites", []string{"list", "extra"}}, {"sites", []string{"add"}},
		{"people", []string{"list", "--to", areaTestPeer}},
		{"sites", []string{"list", "--state"}}, {"sites", []string{"list", "--state="}},
		{"sites", []string{"list", "--state=x", "--state=y"}},
		{"sites", []string{"list", "--url", "https://example.invalid"}},
		{"messages", []string{"list"}}, {"messages", []string{"list", "--peer", "nothex"}},
		{"messages", []string{"send", "--to", "abcd", "--body", "text"}},
		{"messages", []string{"send", "--to", areaTestPeer}},
		{"messages", []string{"send", "--to", areaTestPeer, "--body", "  "}},
		{"messages", []string{"send", "--to", areaTestPeer, "--body", strings.Repeat("x", (32<<10)+1)}},
	} {
		var out, diagnostic bytes.Buffer
		if code := areaCommand(tc.area, tc.args, &out, &diagnostic); code != 2 || out.Len() != 0 {
			t.Fatalf("%s %v: exit=%d stdout=%s stderr=%s", tc.area, tc.args, code, &out, &diagnostic)
		}
	}
	for _, port := range []int{-1, 0, 65536} {
		path := filepath.Join(t.TempDir(), "state.json")
		if err := state.Save(path, state.State{HTTPPort: port}); err != nil {
			t.Fatal(err)
		}
		var out, diagnostic bytes.Buffer
		if code := areaCommand("network", []string{"status", "--state", path}, &out, &diagnostic); code != 1 || out.Len() != 0 {
			t.Fatalf("port %d: exit=%d stdout=%s stderr=%s", port, code, &out, &diagnostic)
		}
	}
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte("not JSON"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, diagnostic bytes.Buffer
	if code := areaCommand("sites", []string{"list", "--state", path}, &out, &diagnostic); code != 1 {
		t.Fatalf("corrupt state exit=%d", code)
	}
	if code := areaCommand("sites", []string{"list", "--state", filepath.Join(t.TempDir(), "absent.json")}, &out, &diagnostic); code != 1 {
		t.Fatalf("missing state exit=%d", code)
	}
}

func TestAreaTimeoutAndProxyIsolation(t *testing.T) {
	var proxyCalls atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { proxyCalls.Add(1) }))
	defer proxy.Close()
	t.Setenv("HTTP_PROXY", proxy.URL)
	t.Setenv("HTTPS_PROXY", proxy.URL)
	t.Setenv("NO_PROXY", "")
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer server.Close()
	var out, diagnostic bytes.Buffer
	start := time.Now()
	if code := areaCommand("network", []string{"status", "--state", areaTestState(t, server)}, &out, &diagnostic); code != 1 {
		t.Fatalf("timeout exit=%d", code)
	}
	if elapsed := time.Since(start); elapsed > 8*time.Second || elapsed < 4*time.Second {
		t.Fatalf("unbounded or unexpected timeout: %v", elapsed)
	}
	if proxyCalls.Load() != 0 || out.Len() != 0 {
		t.Fatalf("proxy calls=%d stdout=%s", proxyCalls.Load(), &out)
	}
	// A dead persisted port fails, rather than searching for another server.
	dead := httptest.NewServer(http.NotFoundHandler())
	path := areaTestState(t, dead)
	dead.Close()
	if code := areaCommand("sites", []string{"list", "--state", path}, &out, &diagnostic); code != 1 {
		t.Fatalf("dead port exit=%d", code)
	}
}

func TestAreaHelp(t *testing.T) {
	for _, area := range []string{"sites", "people", "messages", "network"} {
		var out, diagnostic bytes.Buffer
		if code := areaCommand(area, []string{"--help"}, &out, &diagnostic); code != 0 || diagnostic.Len() != 0 {
			t.Fatalf("%s help exit=%d stderr=%s", area, code, &diagnostic)
		}
		for _, command := range []string{"sites list", "sites add", "sites remove", "sites rescan", "sites logs SLUG", "sites restart SLUG", "sites open SLUG", "people list|identity", "messages list --peer HEX", "messages send --to HEX --body TEXT", "network status", "--state", "--config"} {
			if !strings.Contains(out.String(), command) {
				t.Errorf("help missing %q", command)
			}
		}
		if strings.Contains(out.String(), "bundle") {
			t.Fatal("help advertises an unbuilt bundle feature")
		}
	}
}
