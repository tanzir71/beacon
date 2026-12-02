package dashboard

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/links/lighthouse"
)

func TestLighthouseAssetsRemainLazyAndLocalized(t *testing.T) {
	h, err := New(nil)
	if err != nil {
		t.Fatal(err)
	}
	page := httptest.NewRecorder()
	h.ServeHTTP(page, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/_beacon/", nil))
	if strings.Contains(page.Body.String(), "lighthouse-confirm") || strings.Contains(page.Body.String(), "lighthouse.cliHelp") {
		t.Fatal("Home eagerly included lighthouse controls/copy")
	}
	for _, path := range []string{"/_beacon/lighthouse.js", "/_beacon/lighthouse.css", "/_beacon/i18n/lighthouse/en.json", "/_beacon/i18n/lighthouse/bn.json"} {
		response := httptest.NewRecorder()
		h.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		if response.Code != 200 {
			t.Fatal("lazy lighthouse asset unavailable", path, response.Code)
		}
		if strings.HasSuffix(path, ".json") {
			var catalog map[string]string
			if json.Unmarshal(response.Body.Bytes(), &catalog) != nil || catalog["title"] == "" || catalog["consent"] == "" {
				t.Fatal("missing scoped role/action disclosure", path)
			}
		}
	}
}

func TestLighthouseMutationValidatesSpecificConsentBeforeCallingOwner(t *testing.T) {
	calls := 0
	h, err := NewWithOptions(nil, Options{Lighthouse: LighthouseActions{
		Snapshot: func(context.Context) (lighthouse.Snapshot, error) {
			return lighthouse.Snapshot{Role: lighthouse.Rendezvous, Available: true, ConnectionLimit: 32}, nil
		},
		Enable:  func(context.Context, string, bool) error { calls++; return nil },
		Disable: func(context.Context) error { calls++; return nil },
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		body, suffix, origin string
		csrf                 bool
		want                 int
	}{
		{`{"role":"mailbox","confirmed":true}`, "/start", "", true, 400},
		{`{"role":"rendezvous"}`, "/start", "", true, 400},
		{`{"role":"rendezvous","confirmed":false}`, "/start", "", true, 400},
		{`{"role":"rendezvous","role":"relay","confirmed":true}`, "/start", "", true, 400},
		{`{"Role":"rendezvous","confirmed":true}`, "/start", "", true, 400},
		{`{"role":"rendezvous","confirmed":"true"}`, "/start", "", true, 400},
		{`{"role":"observation","confirmed":false}`, "/start", "", true, 400},
		{`{"role":"relay","confirmed":false}`, "/start", "", true, 400},
		{`{"role":null,"confirmed":true}`, "/start", "", true, 400},
		{`{"role":123,"confirmed":true}`, "/start", "", true, 400},
		{`{"role":null}`, "/stop", "", true, 400},
		{`{"role":""}`, "/stop", "", true, 400},
		{`{"role":[]}`, "/stop", "", true, 400},
		{`{"role":"mailbox"}`, "/stop", "", true, 400},
		{`{"confirmed":true}`, "/stop", "", true, 400},
		{`{"role":"rendezvous","confirmed":true}`, "/start", "", false, 403},
		{`{"role":"rendezvous","confirmed":true}`, "/start", "http://attacker.example", true, 403},
	} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://beacon.test/_beacon/api/network/lighthouse"+test.suffix, strings.NewReader(test.body))
		if test.csrf {
			authorizeTestMutation(request, h.(*handler).csrfToken)
		}
		if test.origin != "" {
			request.Header.Set("Origin", test.origin)
		}
		response := httptest.NewRecorder()
		h.ServeHTTP(response, request)
		if response.Code != test.want || calls != 0 {
			t.Fatal("invalid consent reached the role owner", test, response.Code, calls)
		}
	}
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://beacon.test/_beacon/api/network/lighthouse/start", strings.NewReader(`{"role":"rendezvous","confirmed":true}`))
	authorizeTestMutation(request, h.(*handler).csrfToken)
	response := httptest.NewRecorder()
	h.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted || calls != 1 {
		t.Fatal("specific valid action did not reach the owner", response.Code, calls)
	}
}
