package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/discovery"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

func TestHTTPSStatusRetainsRequestedDiagnosticLanguage(t *testing.T) {
	directory := t.TempDir()
	controller := newLocalHTTPSController(localHTTPSOptions{
		StateDirectory: directory, PreferredPort: 65536,
		Handler: func() http.Handler { return http.NotFoundHandler() },
	})
	if err := controller.SetEnabled(t.Context(), true); err == nil {
		t.Fatal("invalid port unexpectedly enabled HTTPS")
	}
	handler, err := dashboard.NewWithOptions(nil, dashboard.Options{LocalHTTPSStatus: controller.Status})
	if err != nil {
		t.Fatal(err)
	}
	for _, language := range []string{"bn-Latn", "en", "bn-Latn"} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://beacon.test/_beacon/api/status", nil)
		request.Header.Set("Accept-Language", language)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		var payload struct {
			HTTPS dashboard.LocalHTTPSStatus `json:"https"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil || response.Code != http.StatusOK {
			t.Fatalf("status %d: %v", response.Code, err)
		}
		want := "Local HTTPS is off: HTTPS port 65536 is invalid"
		if language == "bn-Latn" {
			want = "Local HTTPS bondho: HTTPS port 65536 thik nei"
		}
		if payload.HTTPS.Warning != want || payload.HTTPS.Enabled {
			t.Fatalf("%s lost diagnostic language/state: %#v", language, payload.HTTPS)
		}
	}
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 0 {
		t.Fatalf("reading localized status created material: %v %v", entries, err)
	}
	if strings.Contains(controller.Status().Warning, "bondho") {
		t.Fatal("rendering mutated the controller's diagnostic")
	}
}

type failedSecurityTrustStore struct {
	cause              error
	installs, removals int
}

func (store *failedSecurityTrustStore) InstallFile(string) error {
	store.installs++
	return store.cause
}
func (store *failedSecurityTrustStore) UninstallFile(string) error {
	store.removals++
	return store.cause
}

type securityFileRecord struct {
	content  []byte
	mode     fs.FileMode
	modified int64
}

func securityFiles(t *testing.T, directory string) map[string]securityFileRecord {
	t.Helper()
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	result := make(map[string]securityFileRecord)
	if err := fs.WalkDir(root.FS(), ".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		content, err := root.ReadFile(path)
		if err != nil {
			return err
		}
		result[path] = securityFileRecord{content, info.Mode(), info.ModTime().UnixNano()}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestFailedTrustAndStoppedTLSKeepHonestLocalizedStatus(t *testing.T) {
	directory := t.TempDir()
	cause := &os.PathError{Op: "open", Path: "raw %v {0} বাংলা", Err: os.ErrPermission}
	store := &failedSecurityTrustStore{cause: cause}
	port := reserveLocalHTTPSTestPort(t)
	controller := newLocalHTTPSController(localHTTPSOptions{
		Bind: "127.0.0.1", PreferredPort: port, StateDirectory: directory, Hostname: "security-fixture",
		TrustStore: store, Handler: func() http.Handler {
			return http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(response, "TLS still serves")
			})
		},
	})
	if err := controller.SetEnabled(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := controller.Shutdown(ctx); err != nil {
			t.Error(err)
		}
	})
	before := securityFiles(t, directory)
	if err := controller.SetTrust(true); !errors.Is(err, cause) {
		t.Fatalf("trust action lost its cause: %v", err)
	}
	handler, err := dashboard.NewWithOptions(nil, dashboard.Options{LocalHTTPSStatus: controller.Status})
	if err != nil {
		t.Fatal(err)
	}
	api := httptest.NewServer(handler)
	t.Cleanup(api.Close)
	check := func(stopped bool) {
		t.Helper()
		for _, language := range []string{"bn-Latn", "en", "bn-Latn"} {
			request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, api.URL+"/_beacon/api/status", nil)
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Accept-Language", language)
			response, err := api.Client().Do(request)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(response.Body)
			_ = response.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			var payload struct {
				HTTPS dashboard.LocalHTTPSStatus `json:"https"`
			}
			if err := json.Unmarshal(body, &payload); err != nil || response.StatusCode != http.StatusOK {
				t.Fatalf("status %d: %v", response.StatusCode, err)
			}
			want := "Local HTTPS needs attention: install Beacon local trust: " + cause.Error()
			if language != "en" {
				want = "Local HTTPS-er dike nojor din: Beacon-er local certificate bishwasto kora jayni: " + cause.Error()
			}
			if stopped {
				want = "The local HTTPS listener stopped: "
				if language != "en" {
					want = "Local HTTPS listener bondho hoye geche: "
				}
			}
			if payload.HTTPS.Enabled == stopped || payload.HTTPS.TrustInstalled || !strings.Contains(payload.HTTPS.Warning, want) {
				t.Fatalf("dishonest or untranslated status: %#v, want %q", payload.HTTPS, want)
			}
			if bytes.Contains(body, []byte("PRIVATE KEY")) || bytes.Contains(body, []byte("Diagnostic")) {
				t.Fatal("status exposed internal diagnostic/key material")
			}
		}
	}
	check(false)
	root, err := controller.RootCertificate()
	if err != nil {
		t.Fatal(err)
	}
	client := localHTTPSTestClient(t, root)
	defer client.CloseIdleConnections()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://127.0.0.1:"+strconv.Itoa(port)+"/", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(request) // #nosec G107 -- owned loopback TLS listener and test root.
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if err != nil || string(body) != "TLS still serves" {
		t.Fatalf("trust failure changed the HTTPS listener: %q %v", body, err)
	}
	if err := controller.listener.Close(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for controller.Status().Enabled && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	check(true)
	if store.installs != 1 || store.removals != 0 || !reflect.DeepEqual(before, securityFiles(t, directory)) {
		t.Fatal("rendering repeated trust actions or changed certificate files")
	}
}

func TestNestedCertificateDiagnosticsDoNotReplaceBrokenKeys(t *testing.T) {
	directory := t.TempDir()
	ca := filepath.Join(directory, "ca")
	if err := os.Mkdir(ca, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"root.pem", "root-key.pem"} {
		if err := os.WriteFile(filepath.Join(ca, name), []byte("owned invalid private fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	before := securityFiles(t, directory)
	controller := newLocalHTTPSController(localHTTPSOptions{Bind: "127.0.0.1", PreferredPort: reserveLocalHTTPSTestPort(t), StateDirectory: directory, Handler: func() http.Handler { return http.NotFoundHandler() }})
	err := controller.SetEnabled(t.Context(), true)
	if err == nil {
		t.Fatal("broken root unexpectedly enabled HTTPS")
	}
	want := "Local root certificate pora jayni: CERTIFICATE PEM block nei"
	if got := i18n.ErrorText("bn-Latn", err); got != want {
		t.Fatalf("nested certificate error lost language: %q", got)
	}
	handler, err := dashboard.NewWithOptions(nil, dashboard.Options{LocalHTTPSStatus: controller.Status})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://beacon.test/_beacon/api/status?lang=bn", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	var payload struct {
		HTTPS dashboard.LocalHTTPSStatus `json:"https"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.HTTPS.Warning != "Local HTTPS bondho: "+want || payload.HTTPS.Enabled || payload.HTTPS.TrustInstalled {
		t.Fatalf("nested status: %#v", payload.HTTPS)
	}
	if !reflect.DeepEqual(before, securityFiles(t, directory)) {
		t.Fatal("failure/status replaced broken keys or created leaf material")
	}
}

func TestUnreadableTrustStatusDoesNotKeepAPositiveTrustClaim(t *testing.T) {
	directory := t.TempDir()
	ca := filepath.Join(directory, "ca")
	if err := os.Mkdir(ca, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ca, "root.pem"), []byte("not a certificate"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := securityFiles(t, directory)
	controller := newLocalHTTPSController(localHTTPSOptions{StateDirectory: directory})
	controller.trustInstalled = true // A previous successful trust action is stale evidence.
	for _, language := range []string{"en", "bn"} {
		status := controller.Status()
		if status.TrustInstalled || !status.RootAvailable || status.Enabled {
			t.Fatalf("unreadable root became a positive trust claim: %#v", status)
		}
		want := "Could not read local certificate trust: beacon local root is not a PEM certificate"
		if language == "bn" {
			want = "Local certificate-er bishwas jachai kora jayni: Beacon-er local root PEM certificate noy"
		}
		if got := i18n.ErrorText(language, status.Diagnostic); got != want {
			t.Fatalf("trust diagnostic = %q, want %q", got, want)
		}
	}
	if !reflect.DeepEqual(before, securityFiles(t, directory)) {
		t.Fatal("reading trust status repaired certificate material")
	}
	if err := os.Remove(filepath.Join(ca, "root.pem")); err != nil {
		t.Fatal(err)
	}
	before = securityFiles(t, directory)
	missing := controller.Status()
	if missing.TrustInstalled || missing.RootAvailable || !errors.Is(missing.Diagnostic, os.ErrNotExist) {
		t.Fatalf("deleted root reused stale positive trust: %#v", missing)
	}
	if !strings.Contains(i18n.ErrorText("bn", missing.Diagnostic), "Local certificate-er bishwas jachai kora jayni") {
		t.Fatal("missing-root warning lost its language")
	}
	if !reflect.DeepEqual(before, securityFiles(t, directory)) {
		t.Fatal("missing-root status recreated certificate material")
	}
}

func TestTailscaleCLIStatusKeepsMachineFactsAndLocalizesCopy(t *testing.T) {
	for _, language := range []string{"en", "bn-Latn"} {
		var output, diagnostic bytes.Buffer
		stdout, stderr := commandOutput{Writer: &output, language: language}, commandOutput{Writer: &diagnostic, language: language}
		calls := 0
		probes := discovery.TailscaleProbes{GOOS: "linux", LookPath: func(string) (string, error) { return "/fixture/tailscale", nil }, Run: func(_ context.Context, _ string, arguments ...string) ([]byte, error) {
			calls++
			if !reflect.DeepEqual(arguments, []string{"status", "--json"}) {
				t.Fatalf("status tried a mutation: %v", arguments)
			}
			return []byte(`{"BackendState":"Stopped"}`), nil
		}}
		if code := tailscaleCommandWithProbes([]string{"status"}, stdout, stderr, probes); code != 0 {
			t.Fatalf("status exit=%d: %s", code, &diagnostic)
		}
		var payload struct{ State, Host, Message string }
		if err := json.Unmarshal(output.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		want := "Tailscale is stopped."
		if language != "en" {
			want = "Tailscale bondho ache."
		}
		if calls != 1 || payload.State != "Stopped" || payload.Host != "" || !strings.Contains(payload.Message, want) {
			t.Fatalf("CLI lost facts/copy: %s", &output)
		}
		output.Reset()
		diagnostic.Reset()
		cause := errors.New("external %v {0} বাংলা")
		probes.Run = func(context.Context, string, ...string) ([]byte, error) { return nil, cause }
		if code := tailscaleCommandWithProbes([]string{"status"}, stdout, stderr, probes); code != 1 || !strings.Contains(diagnostic.String(), cause.Error()) {
			t.Fatalf("CLI lost failure/data: %d %s", code, &diagnostic)
		}
		if language != "en" && !strings.Contains(diagnostic.String(), "Tailscale-er obostha pora jayni") {
			t.Fatalf("CLI nested error stayed English: %s", &diagnostic)
		}
	}
}
