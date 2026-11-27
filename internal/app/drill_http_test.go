package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/app/drill"
	"github.com/tanzir71/beacon/internal/links/reach"
)

func newRootDrillFixture(t *testing.T) *Runtime {
	t.Helper()
	controller := drill.New(drill.Options{ActiveInternet: func() int { return 0 }, Reach: func(ctx context.Context) (reach.Snapshot, error) {
		if err := ctx.Err(); err != nil {
			return reach.Snapshot{}, err
		}
		now := time.Now().Unix()
		return reach.Snapshot{State: reach.Unknown, Coverage: reach.Coverage{LAN: true}, ObservedAt: now, ValidUntil: now + 60, Evidence: []reach.Evidence{}}, nil
	}})
	r, err := NewRuntime(RuntimeOptions{Sites: func(context.Context) (SitesResources, error) { return SitesResources{}, nil }, Drill: controller})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	waitFor(t, r.Ready)
	if len(r.Services().Snapshot()) != 4 {
		t.Fatal("drill added a fifth service")
	}
	return r
}

func TestDrillMetadataAndReportStayBehindTheLoopbackOperatorBoundary(t *testing.T) {
	r := newRootDrillFixture(t)
	call := func(method, address, token, query string) *httptest.ResponseRecorder {
		request := httptest.NewRequestWithContext(t.Context(), method, "http://beacon.test/_beacon/api/drill"+query, nil)
		request.RemoteAddr = address
		request.Header.Set("X-Beacon-Operator", token)
		response := httptest.NewRecorder()
		r.Handler().ServeHTTP(response, request)
		return response
	}
	for _, caller := range []struct{ address, token string }{{"127.0.0.1:1", ""}, {"127.0.0.1:1", "wrong"}, {"192.168.1.9:1", r.OperatorToken()}} {
		for _, method := range []string{"GET", "HEAD"} {
			if response := call(method, caller.address, caller.token, ""); response.Code != 403 || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("private drill state escaped its operator boundary", response.Code)
			}
		}
	}
	response := call("GET", "127.0.0.1:1", r.OperatorToken(), "")
	var facts drill.Snapshot
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &facts) != nil || !facts.Available || facts.Current != nil || facts.MinDurationSeconds != drill.MinDurationSeconds || facts.MaxDurationSeconds != drill.MaxDurationSeconds {
		t.Fatal("invalid drill capability metadata", response.Code, response.Body.String())
	}
	if response.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("private drill metadata is sniffable")
	}
	if response := call("HEAD", "127.0.0.1:1", r.OperatorToken(), ""); response.Code != 200 || response.Body.Len() != 0 {
		t.Fatal("drill HEAD changed the read contract", response.Code)
	}
	if response := call("GET", "127.0.0.1:1", r.OperatorToken(), "?unexpected=1"); response.Code != 400 {
		t.Fatal("ambiguous drill query accepted", response.Code)
	}
}

func TestDrillJobSurvivesUIReplacementAndStopNeedsItsFreshNonce(t *testing.T) {
	r := newRootDrillFixture(t)
	server := httptest.NewServer(r.Handler())
	defer server.Close()
	call := func(method, path, nonce, origin string, payload []byte) (int, []byte) {
		t.Helper()
		request, err := http.NewRequestWithContext(t.Context(), method, server.URL+path, bytes.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("X-Beacon-Operator", r.OperatorToken())
		request.Header.Set("X-Beacon-CSRF", nonce)
		request.Header.Set("Origin", origin)
		request.Header.Set("Content-Type", "application/json")
		response, err := server.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()
		body, err := io.ReadAll(io.LimitReader(response.Body, 2<<20))
		if err != nil {
			t.Fatal(err)
		}
		return response.StatusCode, body
	}
	freshNonce := func() string {
		t.Helper()
		code, body := call("GET", "/_beacon/api/status", "", "", nil)
		var status struct {
			Token string `json:"csrf_token"`
		}
		if code != 200 || json.Unmarshal(body, &status) != nil || status.Token == "" {
			t.Fatal("UI nonce unavailable", code, string(body))
		}
		return status.Token
	}
	nonce := freshNonce()
	if code, _ := call("POST", "/_beacon/api/drill/start", nonce, "https://invalid.test", []byte(`{"duration_seconds":5}`)); code != 403 {
		t.Fatal("foreign origin admitted a drill", code)
	}
	if code, _ := call("POST", "/_beacon/api/drill/start", nonce, server.URL, []byte(`{"duration_seconds":4}`)); code != 400 {
		t.Fatal("duration below the shared bound admitted", code)
	}
	code, body := call("POST", "/_beacon/api/drill/start", nonce, server.URL, []byte(`{"duration_seconds":5}`))
	var accepted struct {
		ID string `json:"id"`
	}
	if code != 202 || json.Unmarshal(body, &accepted) != nil || len(accepted.ID) != 32 {
		t.Fatal("drill was not admitted asynchronously", code, string(body))
	}
	if err := r.Services().Stop("ui"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return r.Services().Snapshot()["ui"].State == "stopped" })
	code, body = call("GET", "/_beacon/api/drill", "", "", nil)
	var snapshot drill.Snapshot
	if code != 200 || json.Unmarshal(body, &snapshot) != nil || snapshot.Current == nil || snapshot.Current.ID != accepted.ID {
		t.Fatal("UI replacement erased the root-owned drill", code, string(body))
	}
	stop, err := json.Marshal(map[string]string{"id": accepted.ID})
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := call("POST", "/_beacon/api/drill/stop", nonce, server.URL, stop); code != 503 {
		t.Fatal("stopped UI admitted a mutation", code)
	}
	if err := r.Services().Start("ui"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, r.Ready)
	if code, _ := call("POST", "/_beacon/api/drill/stop", nonce, server.URL, stop); code != 403 {
		t.Fatal("old UI nonce stopped a drill", code)
	}
	if code, _ := call("POST", "/_beacon/api/drill/stop", freshNonce(), server.URL, stop); code != 202 {
		t.Fatal("fresh UI nonce could not request stop", code)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	code, body = call("GET", "/_beacon/api/drill", "", "", nil)
	if code != 200 || json.Unmarshal(body, &snapshot) != nil || snapshot.Available || snapshot.Current == nil || snapshot.Current.State != "canceled" && snapshot.Current.State != "completed" {
		t.Fatal("root close failed to join the admitted drill", code, string(body))
	}
}
