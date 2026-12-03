package firstrun

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/identity"
)

func TestSetupRecoverySmoke(t *testing.T) {
	start := func() (Options, string) {
		t.Helper()
		options := testOptions(t)
		opened := make(chan string, 1)
		options.OpenBrowser = func(address string) error { opened <- address; return nil }
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { _, err := Run(ctx, options); done <- err }()
		t.Cleanup(func() {
			cancel()
			select {
			case err := <-done:
				if err != nil && !errors.Is(err, context.Canceled) {
					t.Error(err)
				}
			case <-time.After(5 * time.Second):
				t.Error("setup owner did not join")
			}
		})
		select {
		case address := <-opened:
			return options, address
		case <-time.After(5 * time.Second):
			t.Fatal("setup did not open")
			return Options{}, ""
		}
	}
	client := &http.Client{Timeout: 5 * time.Second}
	defer client.CloseIdleConnections()
	post := func(address, path string, form url.Values) (int, string, http.Header) {
		t.Helper()
		request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, address+path, strings.NewReader(form.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Origin", testSetupOrigin(address))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		return response.StatusCode, string(body), response.Header
	}
	first, address := start()
	keyPath := filepath.Join(filepath.Dir(first.StatePath), "identity.key")
	if !strings.HasPrefix(address, testSetupOrigin(address)+"/setup/") {
		t.Fatal("setup did not use a private invocation URL")
	}
	response, err := client.Get(testSetupOrigin(address) + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if response.StatusCode != 403 || strings.Contains(string(body), "/setup/") {
		t.Fatal("private setup capability was exposed")
	}
	status, _, _ := post(testSetupOrigin(address)+"/", "backup", url.Values{})
	if status != 403 {
		t.Fatal("backup allowed without private URL", status)
	}
	if _, err := os.Lstat(keyPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unauthorized backup created a key")
	}
	status, page, headers := post(address, "backup?lang=en", url.Values{})
	if status != 200 || headers.Get("Cache-Control") != "no-store" || headers.Get("Referrer-Policy") != "same-origin" {
		t.Fatal("private backup failed", status)
	}
	match := regexp.MustCompile(`<textarea[^>]*id="recovery-code"[^>]*>(nsec1[a-z0-9]{58})</textarea>`).FindStringSubmatch(page)
	if len(match) != 2 {
		t.Fatal("backup did not produce a complete SDK recovery code")
	}
	code := match[1]
	assertAbsent(t, first.StatePath)
	assertAbsent(t, first.ConfigPath)
	original, err := identity.Load(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	second, target := start()
	secondKey := filepath.Join(filepath.Dir(second.StatePath), "identity.key")
	status, _, _ = post(target, "restore", url.Values{"recovery_code": {code[:62] + "!"}})
	if status != 400 {
		t.Fatal("bad code accepted")
	}
	assertAbsent(t, secondKey)
	status, page, _ = post(target, "restore?lang=en", url.Values{"recovery_code": {code}})
	if status != 200 || !strings.Contains(page, "Identity restored") || strings.Contains(page, code) {
		t.Fatal("restore failed or echoed a secret", status)
	}
	restored, err := identity.Load(secondKey)
	if err != nil {
		t.Fatal(err)
	}
	if restored.PeerID() != original.PeerID() || restored.NostrPublicKey() != original.NostrPublicKey() {
		t.Fatal("first-run recovery changed an identity")
	}
	status, _, _ = post(address, "start", url.Values{"display_name": {"First"}})
	if status != 200 {
		t.Fatal("backup prevented setup completion", status)
	}
	status, _, _ = post(target, "start", url.Values{"display_name": {"Restored"}})
	if status != 200 {
		t.Fatal("restore prevented setup completion", status)
	}
}
