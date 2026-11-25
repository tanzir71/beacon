package firstrun

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pelletier/go-toml/v2"
)

func TestSetupPreferencesKeepOriginHostAndBodyGuards(t *testing.T) {
	t.Parallel()
	options := testOptions(t)
	const origin = "http://127.0.0.1:12345"
	handler := setupHandler(t.Context(), options, origin, make(chan completion, 1))
	for _, test := range []struct {
		name, origin, host, site, body string
		status                         int
	}{
		{"missing origin", "", "127.0.0.1:12345", "", "display_name=Rafi", http.StatusForbidden},
		{"foreign origin", "http://example.test", "127.0.0.1:12345", "", "display_name=Rafi", http.StatusForbidden},
		{"foreign host", origin, "example.test", "", "display_name=Rafi", http.StatusForbidden},
		{"cross site", origin, "127.0.0.1:12345", "cross-site", "display_name=Rafi", http.StatusForbidden},
		{"oversized body", origin, "127.0.0.1:12345", "same-origin", "display_name=" + strings.Repeat("x", 17<<10), http.StatusBadRequest},
		{"unvalidated draft", origin, "127.0.0.1:12345", "same-origin", "display_name=&apps_root=not-existing&autostart=on", http.StatusOK},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, origin+"/preferences?lang=bn&theme=dark", strings.NewReader(test.body))
			request.Host = test.host
			request.Header.Set("Origin", test.origin)
			request.Header.Set("Sec-Fetch-Site", test.site)
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.status {
				t.Fatalf("status %d, want %d", response.Code, test.status)
			}
			assertAbsent(t, options.ConfigPath)
			assertAbsent(t, options.StatePath)
			assertAbsent(t, filepath.Join(filepath.Dir(options.StatePath), "identity.key"))
		})
	}
}

func TestSetupLocalizesAndPreservesDraftWithoutInitializing(t *testing.T) {
	options := testOptions(t)
	opened := make(chan string, 1)
	options.OpenBrowser = func(address string) error { opened <- address; return nil }
	var autostarts atomic.Int32
	options.EnableAutostart = func(string) error { autostarts.Add(1); return nil }
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { _, err := Run(ctx, options); done <- err }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("setup shutdown: %v", err)
		}
	})
	var address string
	select {
	case address = <-opened:
	case <-time.After(5 * time.Second):
		t.Fatal("setup did not open")
	}
	client := &http.Client{Timeout: 5 * time.Second}
	read := func(request *http.Request) (int, string, http.Header) {
		t.Helper()
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()
		body, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		return response.StatusCode, string(body), response.Header
	}
	get, _ := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	get.Header.Set("Accept-Language", "bn-BD,en;q=0.8")
	status, page, _ := read(get)
	if status != 200 || !strings.Contains(page, `lang="bn-Latn"`) || !strings.Contains(page, "Apnar nam diye shuru korun") {
		t.Errorf("setup did not render Banglish before JavaScript")
	}
	font, _ := http.NewRequestWithContext(ctx, http.MethodGet, address+"_beacon/anek-latin.woff2", nil)
	status, _, headers := read(font)
	if status != 200 || headers.Get("Content-Type") != "font/woff2" {
		t.Errorf("setup does not serve its bundled interface font: %d %v", status, headers)
	}
	draftPath := filepath.Join(t.TempDir(), "not-created")
	form := url.Values{"display_name": {"<b>Rafi</b>"}, "apps_root": {draftPath}, "autostart": {"on"}}
	post, _ := http.NewRequestWithContext(ctx, http.MethodPost, address+"preferences?lang=en&theme=dark", strings.NewReader(form.Encode()))
	post.Header.Set("Origin", strings.TrimSuffix(address, "/"))
	post.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	status, page, _ = read(post)
	if status != 200 || !strings.Contains(page, `lang="en"`) || !strings.Contains(page, `data-beacon-theme="dark"`) || !strings.Contains(page, `value="&lt;b&gt;Rafi&lt;/b&gt;"`) || !strings.Contains(page, draftPath) || !strings.Contains(page, "checked") {
		t.Fatalf("language/theme preference lost the safe draft: status %d", status)
	}
	assertAbsent(t, options.StatePath)
	assertAbsent(t, options.ConfigPath)
	assertAbsent(t, filepath.Join(filepath.Dir(options.StatePath), "identity.key"))
	assertAbsent(t, draftPath)
	if autostarts.Load() != 0 {
		t.Fatal("a preference change enabled autostart")
	}
	finish, _ := http.NewRequestWithContext(ctx, http.MethodPost, address+"start?lang=bn&theme=light", strings.NewReader("display_name=Rafi"))
	finish.Header.Set("Origin", strings.TrimSuffix(address, "/"))
	finish.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	status, page, _ = read(finish)
	if status != 200 || !strings.Contains(page, `lang="bn-Latn"`) || !strings.Contains(page, "Apnar porichoy toiri") {
		t.Fatalf("completion did not retain Banglish: %d %q", status, page)
	}
	data, err := os.ReadFile(options.ConfigPath) // #nosec G304 -- testOptions' owned config file.
	if err != nil {
		t.Fatal(err)
	}
	var preferences struct {
		People struct{ Language string }
		Sites  struct{ Dashboard struct{ Theme string } }
	}
	if err := toml.Unmarshal(data, &preferences); err != nil || preferences.People.Language != "bn" || preferences.Sites.Dashboard.Theme != "light" {
		t.Fatalf("selected setup preferences were not saved: %#v %v", preferences, err)
	}
}
