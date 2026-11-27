package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/tanzir71/beacon/internal/bundle"
)

func TestBundleBrowserCapabilitiesArePrivateReadOnlyAndIndependentOfUI(t *testing.T) {
	fixture := newBundleRuntimeFixture(t)
	call := func(method, address, token, query string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequestWithContext(t.Context(), method, "http://beacon.test/_beacon/api/bundle"+query, nil)
		request.RemoteAddr = address
		request.Header.Set("X-Beacon-Operator", token)
		response := httptest.NewRecorder()
		fixture.Handler().ServeHTTP(response, request)
		return response
	}
	for _, caller := range []struct{ address, token string }{
		{"127.0.0.1:1", ""}, {"127.0.0.1:1", "incorrect"}, {"192.168.1.9:1", fixture.OperatorToken()},
	} {
		for _, method := range []string{"GET", "HEAD"} {
			if response := call(method, caller.address, caller.token, ""); response.Code != http.StatusForbidden || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("private capability facts escaped the loopback operator boundary", response.Code)
			}
		}
	}
	check := func(available bool) {
		t.Helper()
		response := call("GET", "127.0.0.1:1", fixture.OperatorToken(), "")
		var facts struct {
			Available          bool  `json:"available"`
			Messages           bool  `json:"messages"`
			AddressBook        bool  `json:"address_book"`
			HasJob             *bool `json:"has_job"`
			MaxArchiveBytes    int   `json:"max_archive_bytes"`
			MaxChunkBytes      int   `json:"max_chunk_bytes"`
			MinPassphraseRunes int   `json:"min_passphrase_runes"`
			MaxPassphraseBytes int   `json:"max_passphrase_bytes"`
		}
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &facts) != nil {
			t.Fatal("browser capability response", response.Code, response.Body.String())
		}
		if facts.Available != available || !facts.Messages || !facts.AddressBook || facts.HasJob == nil || *facts.HasJob || facts.MaxArchiveBytes != bundle.MaxArchiveBytes || facts.MaxChunkBytes != MaxBundleChunkBytes || facts.MinPassphraseRunes != bundle.MinPassphraseRunes || facts.MaxPassphraseBytes != bundle.MaxPassphraseBytes {
			t.Fatal("browser limits or owner facts drifted from their real boundaries", facts)
		}
		if response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatal("capability facts acquired a shared cache or sniffable response")
		}
	}
	check(true)
	if response := call("HEAD", "127.0.0.1:1", fixture.OperatorToken(), ""); response.Code != http.StatusOK || response.Body.Len() != 0 {
		t.Fatal("capability HEAD did not preserve the read contract", response.Code, response.Body.Len())
	}
	if response := call("POST", "127.0.0.1:1", fixture.OperatorToken(), ""); response.Code != http.StatusMethodNotAllowed || response.Header().Get("Allow") != "GET, HEAD" {
		t.Fatal("capabilities admitted a mutation", response.Code)
	}
	if response := call("GET", "127.0.0.1:1", fixture.OperatorToken(), "?extra=1"); response.Code != http.StatusBadRequest {
		t.Fatal("capabilities accepted an ambiguous query", response.Code)
	}
	if err := fixture.Services().Stop("ui"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return fixture.Services().Snapshot()["ui"].State == "stopped" })
	check(true)
	if _, err := os.Stat(fixture.directory); !os.IsNotExist(err) {
		t.Fatal("capability reads created an unused archive workspace", err)
	}
	if err := fixture.Close(); err != nil {
		t.Fatal(err)
	}
	check(false)
}

func TestBundleBrowserCapabilitiesDoNotAdvertiseDisabledJobs(t *testing.T) {
	runtime, err := NewRuntime(RuntimeOptions{Sites: func(context.Context) (SitesResources, error) { return SitesResources{}, nil }})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://beacon.test/_beacon/api/bundle", nil)
	request.RemoteAddr = "127.0.0.1:1"
	request.Header.Set("X-Beacon-Operator", runtime.OperatorToken())
	response := httptest.NewRecorder()
	runtime.Handler().ServeHTTP(response, request)
	var facts struct {
		Available, Messages bool
		AddressBook         bool `json:"address_book"`
	}
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &facts) != nil || facts.Available || facts.Messages || facts.AddressBook {
		t.Fatal("disabled jobs acquired an advertised owner", response.Code, response.Body.String())
	}
}
