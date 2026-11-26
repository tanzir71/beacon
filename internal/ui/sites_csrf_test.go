package ui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/sites/indexer"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

func TestSiteViewKeepsCSRFWithItsInvocationAcrossPublication(t *testing.T) {
	calls := 0
	opts := dashboard.Options{Rescan: func() error { calls++; return nil }}
	view, err := NewSiteView("", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := view.Publish(indexer.Snapshot{}, opts); err != nil {
		t.Fatal(err)
	}
	token := func(v *SiteView) string {
		t.Helper()
		w := httptest.NewRecorder()
		v.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://beacon.test/_beacon/api/status", nil))
		var data struct {
			CSRF string `json:"csrf_token"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil || len(data.CSRF) != 64 {
			t.Fatal("missing invocation token", err)
		}
		return data.CSRF
	}
	original := token(view)
	if err := view.Publish(indexer.Snapshot{Entries: []indexer.Entry{{Slug: "changed", Name: "Changed"}}}, opts); err != nil {
		t.Fatal(err)
	}
	post := func(v *SiteView, csrf, origin string) int {
		t.Helper()
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://beacon.test/_beacon/api/rescan", strings.NewReader(`{}`))
		r.Header.Set("X-Beacon-CSRF", csrf)
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		v.ServeHTTP(w, r)
		return w.Code
	}
	if status := post(view, original, "http://beacon.test"); status != 204 {
		t.Fatalf("publication invalidated an in-flight current token: %d", status)
	}
	if post(view, original, "http://outside.test") != 403 || post(view, "wrong", "http://beacon.test") != 403 {
		t.Fatal("publication weakened mutation checks")
	}
	other, err := NewSiteView("", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := other.Publish(indexer.Snapshot{}, opts); err != nil {
		t.Fatal(err)
	}
	if token(other) == original || post(other, original, "http://beacon.test") != 403 {
		t.Fatal("a different invocation reused the old token")
	}
	if calls != 1 {
		t.Fatalf("rejected mutations reached owner: %d", calls)
	}
}
