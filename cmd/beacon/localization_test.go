package main

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

func TestDashboardLocalizesStructuredControllerError(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	controller := newLocalHTTPSController(localHTTPSOptions{
		StateDirectory: directory,
		PreferredPort:  65536,
		Handler:        func() http.Handler { return http.NotFoundHandler() },
	})
	handler, err := dashboard.NewWithOptions(nil, dashboard.Options{SetLocalHTTPS: controller.SetEnabled})
	if err != nil {
		t.Fatal(err)
	}
	status := httptest.NewRecorder()
	handler.ServeHTTP(status, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://beacon.test/_beacon/api/status", nil))
	var token struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.Unmarshal(status.Body.Bytes(), &token); err != nil || token.CSRFToken == "" {
		t.Fatalf("real dashboard did not provide CSRF: %v", err)
	}
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://beacon.test/_beacon/api/https", strings.NewReader(`{"enabled":true}`))
	request.Header.Set("Origin", "http://beacon.test")
	request.Header.Set("X-Beacon-CSRF", token.CSRFToken)
	request.Header.Set("Accept-Language", "bn-Latn")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusBadGateway || !strings.Contains(response.Body.String(), "HTTPS port 65536 thik nei") {
		t.Fatalf("controller -> real API lost requested language: %d %q", response.Code, response.Body.String())
	}
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 0 {
		t.Fatalf("invalid request created TLS material: %v %v", entries, err)
	}
}

func TestCLIUsesSavedLanguageAndExplicitOverride(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.toml")
	configuration := config.Default()
	configuration.People.Language = "bn"
	if err := config.Save(path, configuration); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		arguments []string
		want      string
	}{
		{[]string{"help"}, "Blackout Beacon manush"},
		{[]string{"--lang=en", "help"}, "Blackout Beacon connects"},
		{[]string{"--lang", "bn-Latn", "people", "--help"}, "Output JSON"},
	} {
		var out, diagnostic bytes.Buffer
		if code := runWithConfigPath(test.arguments, &out, &diagnostic, path); code != 0 || !strings.Contains(out.String(), test.want) {
			t.Errorf("%v: exit=%d output=%q diagnostic=%q", test.arguments, code, &out, &diagnostic)
		}
	}
	var out, diagnostic bytes.Buffer
	if code := runWithConfigPath([]string{"--lang", "bn", "messages", "send", "--to", "wrong"}, &out, &diagnostic, path); code != 2 || !strings.Contains(diagnostic.String(), "64 okkhorer") {
		t.Fatalf("Banglish validation: exit=%d %q", code, &diagnostic)
	}
}

func TestDesktopAdoptsSetupLanguageAndKeepsExplicitOverride(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.toml")
	configuration := config.Default()
	configuration.People.Language = "bn"
	if err := config.Save(path, configuration); err != nil {
		t.Fatal(err)
	}
	for _, explicit := range []bool{false, true} {
		var out, diagnostic bytes.Buffer
		previous := commandOutput{Writer: &diagnostic, language: "en", explicit: explicit}
		stdout, stderr := setupCommandOutputs(commandOutput{Writer: &out, language: "en", explicit: explicit}, previous, path)
		want := "bn"
		if explicit {
			want = "en"
		}
		if commandLocale(stdout) != want || commandLocale(stderr) != want || commandLocale(previous) != "en" {
			t.Fatalf("setup handoff explicit=%v changed the original writer or lost locale", explicit)
		}
		if _, err := stdout.Write([]byte(`{"data":"English বাংলা %v"}`)); err != nil || out.String() != `{"data":"English বাংলা %v"}` {
			t.Fatalf("setup language handoff changed raw output: %q %v", &out, err)
		}
	}
}

func TestCLILanguageDoesNotConsumeMessageBody(t *testing.T) {
	t.Parallel()
	const body = "--lang=en"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept-Language") != "bn-Latn" {
			t.Errorf("request language = %q", r.Header.Get("Accept-Language"))
		}
		if r.Method == http.MethodGet && r.URL.Path == "/_beacon/api/status" {
			_, _ = w.Write([]byte(`{"csrf_token":"fixture-token"}`))
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != "/_beacon/api/messages" || r.Header.Get("X-Beacon-CSRF") != "fixture-token" || r.Header.Get("Origin") != "http://"+r.Host {
			t.Error("localized send lost its method, root or CSRF boundary")
		}
		var message struct{ Recipient, Body string }
		if err := json.NewDecoder(r.Body).Decode(&message); err != nil || message.Body != body || message.Recipient != areaTestPeer {
			t.Errorf("localized send changed data: %#v %v", message, err)
		}
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"id":"accepted","body":"--lang=en"}`))
	}))
	defer server.Close()
	var out, diagnostic bytes.Buffer
	arguments := []string{"--lang=bn", "messages", "send", "--state", areaTestState(t, server), "--to", areaTestPeer, "--body", body}
	if code := runWithConfigPath(arguments, &out, &diagnostic, filepath.Join(t.TempDir(), "absent.toml")); code != 0 || strings.TrimSpace(out.String()) != `{"id":"accepted","body":"--lang=en"}` {
		t.Fatalf("localized send exit=%d output=%q diagnostic=%q", code, &out, &diagnostic)
	}
}

func TestCLILanguageTransportStaysAtRecordedAuthority(t *testing.T) {
	t.Parallel()
	calls := 0
	transport := commandLanguageTransport{authority: "127.0.0.1:8123", language: "bn-Latn", base: operatorRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		calls++
		if request.Header.Get("Accept-Language") != "bn-Latn" {
			t.Errorf("forwarded language = %q", request.Header.Get("Accept-Language"))
		}
		return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody}, nil
	})}
	for _, address := range []string{"https://127.0.0.1:8123/_beacon/api/people", "http://127.0.0.1:8124/_beacon/api/people", "http://example.test/_beacon/api/people"} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
		response, err := transport.RoundTrip(request)
		if response != nil && response.Body != nil {
			_ = response.Body.Close()
		}
		if err == nil || calls != 0 {
			t.Fatalf("language transport reached unrecorded authority: %s", address)
		}
	}
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://127.0.0.1:8123/_beacon/api/people", nil)
	response, err := transport.RoundTrip(request)
	if err != nil || response.StatusCode != http.StatusNoContent || calls != 1 || request.Header.Get("Accept-Language") != "" {
		t.Fatalf("recorded request failed or caller's request was modified: calls=%d err=%v", calls, err)
	}
	_ = response.Body.Close()
}

func TestCLIFlagHelpUsesSelectedLanguage(t *testing.T) {
	t.Parallel()
	var out, diagnostic bytes.Buffer
	if code := runWithConfigPath([]string{"--lang=bn", "serve", "--help"}, &out, &diagnostic, filepath.Join(t.TempDir(), "absent.toml")); code != 2 || !strings.Contains(diagnostic.String(), "Byabohar: beacon serve") || !strings.Contains(diagnostic.String(), "choloman obosthar file") {
		t.Fatalf("flag help exit=%d output=%q diagnostic=%q", code, &out, &diagnostic)
	}
}

func TestCLIFormattedCopyAndCatalogKeysStayCentralized(t *testing.T) {
	t.Parallel()
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	humanCopy := regexp.MustCompile(`[A-Za-z]{2,}[ :\t]`)
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			keyIndex, copyIndex := -1, -1
			switch function := call.Fun.(type) {
			case *ast.Ident:
				if function.Name == "commandPrintf" || function.Name == "commandText" {
					keyIndex = 1
				} else if function.Name == "text" && name == "default_mode_tray.go" {
					keyIndex = 0
				}
			case *ast.SelectorExpr:
				owner, ok := function.X.(*ast.Ident)
				if !ok {
					return true
				}
				if owner.Name == "i18n" {
					switch function.Sel.Name {
					case "Errorf":
						keyIndex = 0
					case "Text", "Format":
						keyIndex = 1
					}
				}
				if owner.Name == "fmt" {
					switch function.Sel.Name {
					case "Fprint", "Fprintln", "Fprintf":
						copyIndex = 1
					case "Errorf":
						copyIndex = 0
					}
				} else if owner.Name == "errors" && function.Sel.Name == "New" {
					copyIndex = 0
				}
			}
			for _, index := range []int{keyIndex, copyIndex} {
				if index < 0 || index >= len(call.Args) {
					continue
				}
				literal, ok := call.Args[index].(*ast.BasicLit)
				if !ok || literal.Kind != token.STRING {
					continue // Dynamic OS/log data is not translated.
				}
				value, err := strconv.Unquote(literal.Value)
				if err != nil {
					t.Error(err)
					continue
				}
				if index == keyIndex {
					if function, ok := call.Fun.(*ast.Ident); ok && function.Name == "text" && name == "default_mode_tray.go" {
						value = "tray." + value
					}
					for _, locale := range []string{"en", "bn"} {
						if _, ok := i18n.Table(locale)[value]; !ok {
							t.Errorf("%s lacks %s key %q", set.Position(literal.Pos()), locale, value)
						}
					}
				} else if value != "beacon %s (%s)\n" && humanCopy.MatchString(value) {
					t.Errorf("%s has formatted CLI copy outside the catalog: %q", set.Position(literal.Pos()), value)
				}
			}
			return true
		})
	}
}

func TestCLIRequestsSelectedLanguageWithoutChangingJSONData(t *testing.T) {
	t.Parallel()
	const payload = `{"available":true,"identity":{"name":"English %v বাংলা <b>"},"people":[{"name":"রাফি","status":"ready"}]}`
	var failure atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept-Language") != "bn-Latn" {
			t.Errorf("CLI language header = %q", r.Header.Get("Accept-Language"))
		}
		if failure.Load() {
			http.Error(w, "Porikkhar data %s <b> বাংলা", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/_beacon/api/contacts" {
			_, _ = w.Write([]byte(`{"contacts":[{"name":"Saved %s বাংলা <b>","verified":false}]}`))
			return
		}
		_, _ = w.Write([]byte(payload))
	}))
	defer server.Close()
	arguments := []string{"--lang=bn", "people", "list", "--state", areaTestState(t, server)}
	var out, diagnostic bytes.Buffer
	if code := runWithConfigPath(arguments, &out, &diagnostic, filepath.Join(t.TempDir(), "absent.toml")); code != 0 {
		t.Fatalf("localized list: exit=%d %q", code, &diagnostic)
	}
	var got, want any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(payload), &want); err != nil {
		t.Fatal(err)
	}
	want.(map[string]any)["contacts"] = []any{map[string]any{"name": "Saved %s বাংলা <b>", "verified": false}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("localization changed JSON schema/data: %s", &out)
	}
	failure.Store(true)
	out.Reset()
	diagnostic.Reset()
	if code := runWithConfigPath(arguments, &out, &diagnostic, ""); code != 1 || !strings.Contains(diagnostic.String(), "pawa jacche na") || !strings.Contains(diagnostic.String(), "Porikkhar data %s <b> বাংলা") {
		t.Fatalf("localized server error lost the original data: exit=%d %q", code, &diagnostic)
	}
}

func TestCLILanguagePrefixRejectsInvalidOptionsWithoutEditingConfiguration(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	path := filepath.Join(directory, "absent.toml")
	for _, arguments := range [][]string{
		{"--lang"}, {"--lang="}, {"--lang=fr", "config", "edit"},
		{"--lang=bn", "--lang=en", "help"},
	} {
		var out, diagnostic bytes.Buffer
		if code := runWithConfigPath(arguments, &out, &diagnostic, path); code != 2 || diagnostic.Len() == 0 || out.Len() != 0 {
			t.Errorf("%v: exit=%d out=%q diagnostic=%q", arguments, code, &out, &diagnostic)
		}
	}
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 0 {
		t.Fatalf("language parsing initialized files: %v %v", entries, err)
	}
}
