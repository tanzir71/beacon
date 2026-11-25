package dashboard

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/app/delivery"
)

func TestDeliveryPathsUnavailableNeverInventsPolicy(t *testing.T) {
	handler, err := New(nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/_beacon/api/network/paths?lang=bn", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), "Delivery pother obostha") || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unavailable path owner invented a response: %d %q", response.Code, response.Body.String())
	}
	response = httptest.NewRecorder()
	request = httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/_beacon/api/network/paths", strings.NewReader(`{"mode":"internet"}`))
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatal("path changes bypassed mutation authorization", response.Code)
	}
}

func TestDeliveryPathsKeepsPolicyCapabilityAndMutationEvidenceSeparate(t *testing.T) {
	want := DeliveryPaths{Policy: delivery.Policy{Mode: "automatic"}, LAN: PathState{Supported: true, Allowed: true, Running: true}, Internet: PathState{Allowed: true}}
	changes := 0
	h, err := NewWithOptions(nil, Options{DeliveryPaths: func(context.Context) (DeliveryPaths, error) { return want, nil }, ChangeDeliveryMode: func(_ context.Context, mode string) error {
		changes++
		if mode != "internet" {
			t.Fatal("invalid mode reached owner")
		}
		return nil // Saved, not yet applied.
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		response := httptest.NewRecorder()
		h.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), method, "http://beacon.test/_beacon/api/network/paths", nil))
		if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("snapshot status/cache changed")
		}
		if method == http.MethodHead {
			if response.Body.Len() != 0 {
				t.Fatal("HEAD returned path data")
			}
		} else {
			var got DeliveryPaths
			if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil || got != want {
				t.Fatal("policy invented availability", response.Body.String(), err)
			}
		}
	}
	for _, test := range []struct {
		body   string
		status int
	}{
		{`{"mode":"internet"}`, 204}, {`{"mode":"other"}`, 400}, {`{"mode":"internet","running":true}`, 400}, {`{"mode":"internet"}{}`, 400}, {strings.Repeat(" ", 41<<10), 413},
	} {
		response := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://beacon.test/_beacon/api/network/paths", strings.NewReader(test.body))
		request.Header.Set("Origin", "http://beacon.test")
		request.Header.Set("X-Beacon-CSRF", h.(*handler).csrfToken)
		h.ServeHTTP(response, request)
		if response.Code != test.status {
			t.Fatalf("mode mutation: %d %s", response.Code, response.Body)
		}
	}
	if changes != 1 || want.Policy.Mode != "automatic" {
		t.Fatal("saving invented active policy or invalid mutation reached owner")
	}
}
