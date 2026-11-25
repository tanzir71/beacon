package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestSiteRegistrationUsesStrictMutationBoundary(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	var registered string
	calls := 0
	h, err := NewWithOptions(nil, Options{RegisterSite: func(ctx context.Context, path string) error {
		if ctx == nil {
			t.Fatal("missing request context")
		}
		registered = path
		calls++
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(struct {
		Path string `json:"path"`
	}{folder})
	if err != nil {
		t.Fatal(err)
	}
	token := h.(*handler).csrfToken
	for _, tc := range []struct {
		name, method, body, token, origin string
		code                              int
	}{
		{"get", "GET", "", "", "", 405},
		{"missing csrf", "POST", string(body), "", "http://beacon.test", 403},
		{"foreign origin", "POST", string(body), token, "http://elsewhere.test", 403},
		{"missing origin", "POST", string(body), token, "", 403},
		{"malformed", "POST", `{`, token, "http://beacon.test", 400},
		{"unknown field", "POST", `{"path":"x","upload":true}`, token, "http://beacon.test", 400},
		{"trailing object", "POST", string(body) + `{}`, token, "http://beacon.test", 400},
		{"empty", "POST", `{"path":"  "}`, token, "http://beacon.test", 400},
		{"relative", "POST", `{"path":"relative/site"}`, token, "http://beacon.test", 400},
		{"null byte", "POST", `{"path":"/site\u0000"}`, token, "http://beacon.test", 400},
		{"path bound", "POST", `{"path":"/` + strings.Repeat("x", 4096) + `"}`, token, "http://beacon.test", 413},
		{"request bound", "POST", strings.Repeat(" ", 17<<10), token, "http://beacon.test", 413},
		{"register", "POST", string(body), token, "http://beacon.test", 204},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(context.Background(), tc.method, "http://beacon.test/_beacon/api/sites", strings.NewReader(tc.body))
			req.Header.Set("Origin", tc.origin)
			req.Header.Set("X-Beacon-CSRF", tc.token)
			h.ServeHTTP(r, req)
			if r.Code != tc.code {
				t.Fatalf("got %d %s, want %d", r.Code, r.Body, tc.code)
			}
			if r.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("registration response is cacheable")
			}
			if tc.code == http.StatusNoContent && r.Body.Len() != 0 {
				t.Fatal("registration success must have no body")
			}
		})
	}
	if calls != 1 || registered != folder {
		t.Fatalf("invalid callback invocations: %d %q", calls, registered)
	}
	files, err := os.ReadDir(folder)
	if err != nil || len(files) != 0 {
		t.Fatalf("registration handler changed selected folder: %v %v", files, err)
	}
}

func TestSiteRegistrationUnavailableAndValidationFailureAreExplicit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		register func(context.Context, string) error
		status   int
	}{
		{"unavailable", nil, 503},
		{"missing folder", func(context.Context, string) error { return errors.New("existing folder required") }, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, err := NewWithOptions(nil, Options{RegisterSite: tc.register})
			if err != nil {
				t.Fatal(err)
			}
			body, err := json.Marshal(map[string]string{"path": t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(context.Background(), "POST", "http://beacon.test/_beacon/api/sites", strings.NewReader(string(body)))
			req.Header.Set("Origin", "http://beacon.test")
			req.Header.Set("X-Beacon-CSRF", h.(*handler).csrfToken)
			h.ServeHTTP(r, req)
			if r.Code != tc.status || !strings.Contains(r.Body.String(), map[bool]string{true: "unavailable", false: "existing folder required"}[tc.register == nil]) {
				t.Fatalf("%d %s", r.Code, r.Body)
			}
		})
	}
}
