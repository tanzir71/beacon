package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	beaconr "github.com/tanzir71/beacon/internal/sites/server"
	"github.com/tanzir71/beacon/internal/ui"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

func TestPhoneGuestDashboardBoundarySmoke(t *testing.T) {
	root := t.TempDir()
	id, err := identity.Open(filepath.Join(root, "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	store := events.NewService(events.Options{Identity: id, DatabasePath: filepath.Join(root, "events.db")})
	var rescans atomic.Int32
	runtime, err := NewRuntime(RuntimeOptions{
		Events: store,
		Sites: func(context.Context) (SitesResources, error) {
			return SitesResources{Options: beaconr.Options{Scanner: scanner.Options{Roots: []string{t.TempDir()}}}}, nil
		},
		UI: ui.ServiceOptions{Dashboard: func() dashboard.Options {
			return dashboard.Options{Rescan: func() error { rescans.Add(1); return nil }}
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := runtime.Close(); err != nil {
			t.Error(err)
		}
	})
	waitFor(t, runtime.StartupReady)
	invite, err := store.IssuePhoneInvite(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	phone, err := store.JoinPhone(t.Context(), invite.Token, "Actual hosted phone")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.PhoneSession(t.Context(), phone.Credential); err != nil {
		t.Fatal(err)
	}
	// The public dashboard CSRF token is not an operator capability.
	var status struct {
		CSRF string `json:"csrf_token"`
	}
	if err := json.Unmarshal(runtimeRequest(runtime, "/_beacon/api/status").Body.Bytes(), &status); err != nil || status.CSRF == "" {
		t.Fatal("dashboard not ready", err)
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		for _, path := range []string{"/_beacon/api/rescan", "/_beacon/api/apps/site/restart", "/_beacon/api/messages", "/_beacon/api/network/lighthouse/start", "/_beacon/api/future-control"} {
			req := httptest.NewRequestWithContext(t.Context(), method, "http://beacon.test"+path, strings.NewReader(`{}`))
			req.RemoteAddr = "127.0.0.1:43000"
			req.Header.Set("Origin", "http://beacon.test")
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Beacon-CSRF", status.CSRF)
			req.Header.Set("X-Beacon-Operator", phone.Credential)
			req.AddCookie(&http.Cookie{Name: "beacon_phone", Value: phone.Credential})
			response := httptest.NewRecorder()
			runtime.Handler().ServeHTTP(response, req)
			if response.Code != http.StatusForbidden {
				t.Fatal("guest reached dashboard mutation", method, path, response.Code)
			}
		}
	}
	if rescans.Load() != 0 {
		t.Fatal("guest invoked hosting control")
	}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://beacon.test/_beacon/api/rescan", strings.NewReader(`{}`))
	req.RemoteAddr = "127.0.0.1:43000"
	req.Header.Set("Origin", "http://beacon.test")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Beacon-CSRF", status.CSRF)
	req.Header.Set("X-Beacon-Operator", runtime.OperatorToken())
	response := httptest.NewRecorder()
	runtime.Handler().ServeHTTP(response, req)
	if response.Code < 200 || response.Code >= 300 || rescans.Load() != 1 {
		t.Fatal("local operator lost its control", response.Code, response.Body.String())
	}
}
