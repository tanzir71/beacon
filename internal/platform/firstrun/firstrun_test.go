package firstrun

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/platform/config"
)

func TestIdentityFirstSetupAndStateFileAloneControlsFirstRun(t *testing.T) {
	sandbox := t.TempDir()
	statePath := filepath.Join(sandbox, "state", "state.json")
	configPath := filepath.Join(sandbox, "config", "config.toml")
	appsRoot := filepath.Join(sandbox, "My Apps")
	if err := os.Mkdir(appsRoot, 0o500); err != nil {
		t.Fatal(err)
	}
	opened := make(chan string, 1)
	var autostartCalls atomic.Int32
	options := Options{
		StatePath:       statePath,
		ConfigPath:      configPath,
		DefaultAppsRoot: appsRoot,
		Executable:      filepath.Join(sandbox, "beacon.exe"),
		OpenBrowser: func(address string) error {
			opened <- address
			return nil
		},
		EnableAutostart: func(executable string) error {
			autostartCalls.Add(1)
			if executable != filepath.Join(sandbox, "beacon.exe") {
				t.Fatalf("autostart executable = %q", executable)
			}
			return nil
		},
	}

	type outcome struct {
		result Result
		err    error
	}
	finished := make(chan outcome, 1)
	go func() {
		result, err := Run(context.Background(), options)
		finished <- outcome{result: result, err: err}
	}()

	var wizardURL string
	select {
	case wizardURL = <-opened:
	case <-time.After(5 * time.Second):
		t.Fatal("first-run wizard did not open")
	}
	client := &http.Client{Timeout: 5 * time.Second}
	getRequest, err := http.NewRequestWithContext(context.Background(), http.MethodGet, wizardURL, nil)
	if err != nil {
		t.Fatalf("create first-run request: %v", err)
	}
	response, err := client.Do(getRequest)
	if err != nil {
		t.Fatalf("get first-run screen: %v", err)
	}
	body, err := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if err != nil {
		t.Fatalf("read first-run screen: %v", err)
	}
	page := string(body)
	for _, required := range []string{
		`name="display_name"`,
		`name="apps_root"`,
		`name="autostart"`,
		`type="checkbox"`,
		`type="submit"`,
		`>Start Beacon</button>`,
		`only reads its files`,
	} {
		if !strings.Contains(page, required) {
			t.Errorf("first-run screen does not contain %q", required)
		}
	}
	if strings.Contains(page, "checked") || strings.Contains(page, `value="`+appsRoot+`"`) {
		t.Fatal("autostart or optional folder was selected implicitly")
	}
	start := strings.Index(page, `id="setup-fields"`)
	if start < 0 {
		t.Fatal("setup choices are not grouped separately from appearance controls")
	}
	end := strings.Index(page[start:], "</div>")
	if end < 0 {
		t.Fatal("setup choices are not grouped separately from appearance controls")
	}
	choices := page[start : start+end]
	if controls := strings.Count(choices, "<input") + strings.Count(choices, "<button"); controls != 4 {
		t.Fatalf("first-run setup choices have %d controls, want exactly 4", controls)
	}
	assertAbsent(t, statePath)
	assertAbsent(t, configPath)
	assertAbsent(t, filepath.Join(filepath.Dir(statePath), "identity.key"))

	form := url.Values{
		"display_name": {"  Samira  "},
		"apps_root":    {appsRoot},
		"autostart":    {"on"},
	}
	postRequest, err := http.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		wizardURL+"start",
		strings.NewReader(form.Encode()),
	)
	if err != nil {
		t.Fatalf("create first-run submission: %v", err)
	}
	postRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	postRequest.Header.Set("Origin", testSetupOrigin(wizardURL))
	response, err = client.Do(postRequest)
	if err != nil {
		t.Fatalf("submit first-run screen: %v", err)
	}
	completionPage, readErr := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if readErr != nil {
		t.Fatalf("read first-run completion page: %v", readErr)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("submit status = %d, want 200", response.StatusCode)
	}
	if !strings.Contains(string(completionPage), "Beacon is starting") {
		t.Fatalf("completion page = %q", completionPage)
	}

	var first outcome
	select {
	case first = <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("first-run wizard did not finish")
	}
	if first.err != nil {
		t.Fatalf("first Run: %v", first.err)
	}
	if !first.result.Shown || first.result.AppsRoot != appsRoot || !first.result.Autostart || first.result.DisplayName != "Samira" {
		t.Fatalf("first result = %#v", first.result)
	}
	if autostartCalls.Load() != 1 {
		t.Fatalf("autostart calls = %d, want 1", autostartCalls.Load())
	}
	if _, err := os.Stat(statePath); err != nil {
		t.Fatalf("state marker was not written: %v", err)
	}
	entries, err := os.ReadDir(appsRoot)
	if err != nil || len(entries) != 0 {
		t.Fatalf("site folder was changed: %v, %v", entries, err)
	}
	keyPath := filepath.Join(filepath.Dir(statePath), "identity.key")
	if first.result.IdentityKeyPath != keyPath {
		t.Fatalf("key path = %q", first.result.IdentityKeyPath)
	}
	id, err := identity.Open(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	configuration, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("load first-run config: %v", err)
	}
	if len(configuration.Server.RegisteredApps) != 1 || configuration.Server.RegisteredApps[0] != appsRoot || configuration.People.DisplayName != "Samira" {
		t.Fatalf("configured identity/site = %#v", configuration)
	}

	if err := os.WriteFile(configPath, []byte("invalid config"), 0o600); err != nil {
		t.Fatal(err)
	}
	options.OpenBrowser = func(string) error {
		t.Fatal("second run re-opened the wizard")
		return nil
	}
	second, err := Run(context.Background(), options)
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if second.Shown {
		t.Fatalf("second result = %#v, wizard should stay hidden", second)
	}
	reopened, err := identity.Open(keyPath)
	if err != nil || reopened.PeerID() != id.PeerID() || reopened.NostrPublicKey() != id.NostrPublicKey() {
		t.Fatalf("identity changed on restart: %v", err)
	}
	if autostartCalls.Load() != 1 {
		t.Fatalf("second run changed autostart; calls = %d", autostartCalls.Load())
	}
}

func TestSetupWithoutSiteOrAutostart(t *testing.T) {
	options := testOptions(t)
	if initialized, err := complete(context.Background(), options, "Rafi", "", false); err != nil || !initialized {
		t.Fatalf("complete = %v, %v", initialized, err)
	}
	c, err := config.Load(options.ConfigPath)
	if err != nil || c.People.DisplayName != "Rafi" || len(c.Server.AppsRoots) != 0 || len(c.Server.RegisteredApps) != 0 {
		t.Fatalf("config = %#v, %v", c, err)
	}
	other := testOptions(t)
	if _, err := complete(context.Background(), other, "Rafi", "", false); err != nil {
		t.Fatal(err)
	}
	one, _ := identity.Open(filepath.Join(filepath.Dir(options.StatePath), "identity.key"))
	two, _ := identity.Open(filepath.Join(filepath.Dir(other.StatePath), "identity.key"))
	if one.PeerID() == two.PeerID() || one.NostrPublicKey() == two.NostrPublicKey() {
		t.Fatal("two installations share an identity")
	}
}

func TestBrowserNameOnlySubmissionCompletes(t *testing.T) {
	options := testOptions(t)
	opened := make(chan string, 1)
	options.OpenBrowser = func(address string) error { opened <- address; return nil }
	options.EnableAutostart = func(string) error { return errors.New("autostart must not be enabled implicitly") }
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	done := make(chan completion, 1)
	go func() { result, err := Run(ctx, options); done <- completion{result: result, err: err} }()
	var address string
	select {
	case address = <-opened:
	case <-ctx.Done():
		t.Fatal("setup did not open")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address+"start", strings.NewReader("display_name=Name"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", testSetupOrigin(address))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil || resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "Your identity is ready") {
		t.Fatalf("completion = %d, %q, %v", resp.StatusCode, body, err)
	}
	select {
	case outcome := <-done:
		if outcome.err != nil || !outcome.result.Shown || outcome.result.DisplayName != "Name" || outcome.result.AppsRoot != "" || outcome.result.Autostart {
			t.Fatalf("result = %#v, %v", outcome.result, outcome.err)
		}
	case <-ctx.Done():
		t.Fatal("setup did not complete")
	}
	c, err := config.Load(options.ConfigPath)
	if err != nil || c.People.DisplayName != "Name" || len(c.Server.AppsRoots) != 0 || len(c.Server.RegisteredApps) != 0 {
		t.Fatalf("name-only config = %#v, %v", c, err)
	}
}

func testSetupOrigin(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		panic(err)
	}
	return u.Scheme + "://" + u.Host
}

func testOptions(t *testing.T) Options {
	t.Helper()
	directory := t.TempDir()
	return Options{StatePath: filepath.Join(directory, "state", "state.json"), ConfigPath: filepath.Join(directory, "config.toml")}
}

func TestRetryRetainsIdentityAfterAutostartFailure(t *testing.T) {
	options := testOptions(t)
	options.EnableAutostart = func(string) error { return errors.New("denied") }
	if _, err := complete(context.Background(), options, "First name", "", true); err == nil {
		t.Fatal("autostart failure ignored")
	}
	assertAbsent(t, options.StatePath)
	keyPath := filepath.Join(filepath.Dir(options.StatePath), "identity.key")
	before, err := identity.Open(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := complete(context.Background(), options, "New name", "", false); err != nil {
		t.Fatal(err)
	}
	after, err := identity.Open(keyPath)
	if err != nil || before.PeerID() != after.PeerID() || before.NostrPublicKey() != after.NostrPublicKey() {
		t.Fatalf("retry replaced identity: %v", err)
	}
	c, err := config.Load(options.ConfigPath)
	if err != nil || c.People.DisplayName != "New name" {
		t.Fatalf("retry config = %#v, %v", c, err)
	}
}

func TestSetupRejectsMissingFolderAndInvalidNameWithoutCreatingOutputs(t *testing.T) {
	for _, name := range []string{"", " ", "line\nbreak", strings.Repeat("x", 65)} {
		t.Run(name, func(t *testing.T) {
			options := testOptions(t)
			if _, err := complete(context.Background(), options, name, "", false); err == nil {
				t.Fatal("invalid name accepted")
			}
			assertAbsent(t, filepath.Dir(options.StatePath))
			assertAbsent(t, options.ConfigPath)
		})
	}
	options := testOptions(t)
	missing := filepath.Join(t.TempDir(), "missing")
	if _, err := complete(context.Background(), options, "Name", missing, false); err == nil {
		t.Fatal("nonexistent site folder accepted")
	}
	assertAbsent(t, missing)
	assertAbsent(t, options.ConfigPath)
	assertAbsent(t, filepath.Dir(options.StatePath))
}

func TestExistingStateDoesNotInspectOrRepairIdentityOrConfig(t *testing.T) {
	options := testOptions(t)
	if err := os.MkdirAll(filepath.Dir(options.StatePath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(options.StatePath, []byte("not even JSON"), 0o600); err != nil {
		t.Fatal(err)
	}
	if result, err := Run(context.Background(), options); err != nil || result.Shown {
		t.Fatalf("Run = %#v, %v", result, err)
	}
	assertAbsent(t, options.ConfigPath)
	assertAbsent(t, filepath.Join(filepath.Dir(options.StatePath), "identity.key"))
}

func TestConfigFailureNeverMarksSetupComplete(t *testing.T) {
	options := testOptions(t)
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	options.ConfigPath = filepath.Join(blocker, "nested", "config.toml")
	if _, err := complete(context.Background(), options, "Name", "", false); err == nil {
		t.Fatal("unwritable config accepted")
	}
	assertAbsent(t, options.StatePath)
}

func TestIdentityExistsBeforeCompletionAndCancellationAtAutostartKeepsIt(t *testing.T) {
	options := testOptions(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	keyPath := filepath.Join(filepath.Dir(options.StatePath), "identity.key")
	options.EnableAutostart = func(string) error {
		assertAbsent(t, options.StatePath)
		if _, err := identity.Open(keyPath); err != nil {
			t.Fatal(err)
		}
		cancel()
		return nil
	}
	if _, err := complete(ctx, options, "Name", "", true); !errors.Is(err, context.Canceled) {
		t.Fatalf("completion after cancellation = %v", err)
	}
	assertAbsent(t, options.StatePath)
	before, err := identity.Open(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := complete(context.Background(), options, "Name", "", false); err != nil {
		t.Fatal(err)
	}
	after, err := identity.Open(keyPath)
	if err != nil || before.PeerID() != after.PeerID() {
		t.Fatalf("cancel retry changed key: %v", err)
	}
}

func TestInvalidExistingIdentityIsNotOverwritten(t *testing.T) {
	options := testOptions(t)
	if err := os.MkdirAll(filepath.Dir(options.StatePath), 0o700); err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(filepath.Dir(options.StatePath), "identity.key")
	const invalidKey = "not a key"
	if err := os.WriteFile(keyPath, []byte(invalidKey), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := complete(context.Background(), options, "Name", "", false); err == nil {
		t.Fatal("invalid existing key accepted")
	}
	data, err := os.ReadFile(keyPath) // #nosec G304 -- Fixed identity filename under testOptions' private t.TempDir state directory.
	if err != nil || string(data) != invalidKey {
		t.Fatalf("invalid key modified: %q, %v", data, err)
	}
	assertAbsent(t, options.StatePath)
	assertAbsent(t, options.ConfigPath)
}

func TestChosenSiteContentsStayUntouched(t *testing.T) {
	options := testOptions(t)
	site := t.TempDir()
	index := filepath.Join(site, "index.html")
	const original = "<!doctype html><title>My existing site</title>"
	if err := os.WriteFile(index, []byte(original), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(site, 0o500); err != nil { // #nosec G302 -- Owner-only directory read/traverse permissions intentionally test a non-writable site.
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(site, 0o700) // #nosec G302 -- Restore owner-only directory write/traverse permissions so t.TempDir cleanup can remove the fixture.
		_ = os.Chmod(index, 0o600)
	})
	if _, err := complete(context.Background(), options, "Name", site, false); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(site)
	if err != nil || len(entries) != 1 || entries[0].Name() != "index.html" {
		t.Fatalf("site changed: %v, %v", entries, err)
	}
	data, err := os.ReadFile(index) // #nosec G304 -- Fixed index.html fixture under this test's private t.TempDir site.
	if err != nil || string(data) != original {
		t.Fatalf("site file changed: %q, %v", data, err)
	}
}

func TestCancelledSetupDoesNotCreateIdentity(t *testing.T) {
	options := testOptions(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := complete(ctx, options, "Name", "", false); !errors.Is(err, context.Canceled) {
		t.Fatalf("complete error = %v", err)
	}
	assertAbsent(t, filepath.Dir(options.StatePath))
}

func assertAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("%s should not exist: %v", path, err)
	}
}

func TestBrowserSubmissionSecurityAndRequiredName(t *testing.T) {
	options := testOptions(t)
	opened := make(chan string, 1)
	options.OpenBrowser = func(address string) error { opened <- address; return nil }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := Run(ctx, options); done <- err }()
	var address string
	select {
	case address = <-opened:
	case <-time.After(5 * time.Second):
		t.Fatal("setup did not open")
	}
	client := &http.Client{Timeout: 5 * time.Second}
	for _, tc := range []struct {
		name, origin, host, fetch, form string
		status                          int
	}{
		{"missing origin", "", "", "", "display_name=Name", http.StatusForbidden},
		{"foreign origin", "https://example.invalid", "", "", "display_name=Name", http.StatusForbidden},
		{"null origin", "null", "", "", "display_name=Name", http.StatusForbidden},
		{"foreign host", strings.TrimSuffix(address, "/"), "example.invalid", "", "display_name=Name", http.StatusForbidden},
		{"cross site", strings.TrimSuffix(address, "/"), "", "cross-site", "display_name=Name", http.StatusForbidden},
		{"missing name", strings.TrimSuffix(address, "/"), "", "same-origin", "autostart=on", http.StatusBadRequest},
		{"oversize", strings.TrimSuffix(address, "/"), "", "same-origin", "display_name=" + strings.Repeat("n", 17<<10), http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, address+"start", strings.NewReader(tc.form))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("Origin", tc.origin)
			req.Header.Set("Sec-Fetch-Site", tc.fetch)
			if tc.host != "" {
				req.Host = tc.host
			}
			resp, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode != tc.status {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.status)
			}
			assertAbsent(t, options.ConfigPath)
			assertAbsent(t, filepath.Dir(options.StatePath))
		})
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Run error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancel did not close setup")
	}
}
