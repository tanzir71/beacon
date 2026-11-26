package dashboard

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/reach"
)

func TestReachWithoutOwnerIsUnavailable(t *testing.T) {
	handler, err := New(nil)
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/_beacon/api/network/reach?lang=bn", nil))
	if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), "Pouchhanor poridhi") || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("missing reach owner invented evidence: %d %q", response.Code, response.Body.String())
	}
}

func TestReachAPIKeepsMachineEvidenceAndHeadSemantics(t *testing.T) {
	now := time.Unix(1800000000, 0)
	want := reach.Infer(now, reach.Coverage{LAN: true}, []reach.Observation{{Target: "raw %v {0} <script>", Source: reach.Contact, Scope: reach.ScopeLAN, Transport: reach.LANStream, Answered: true, At: now}})
	h, err := NewWithOptions(nil, Options{NetworkReach: func(context.Context) (reach.Snapshot, error) { return want, nil }})
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodPost} {
		response := httptest.NewRecorder()
		h.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), method, "/_beacon/api/network/reach?lang=bn", nil))
		if method == http.MethodPost {
			if response.Code != 405 || response.Header().Get("Allow") != "GET, HEAD" {
				t.Fatal("reach API accepted a mutation", response.Code)
			}
			continue
		}
		if response.Code != 200 || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(response.Code, response.Header())
		}
		if method == http.MethodHead {
			if response.Body.Len() != 0 {
				t.Fatal("HEAD returned evidence")
			}
			continue
		}
		var got reach.Snapshot
		if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil || got.State != want.State || len(got.Evidence) != 1 || got.Evidence[0] != want.Evidence[0] {
			t.Fatal("API changed protocol/evidence data", got, err)
		}
	}
}
