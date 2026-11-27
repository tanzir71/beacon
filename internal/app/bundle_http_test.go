package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/sites/scanner"
)

func TestBundleReadsSurviveUIReplacementWhileMutationsRequireItsFreshNonce(t *testing.T) {
	fixture := newBundleRuntimeFixture(t)
	server := httptest.NewServer(fixture.Handler())
	defer server.Close()
	request := func(method, path, token, origin string, body []byte) (int, []byte) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, server.URL+path, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Beacon-Operator", fixture.OperatorToken())
		req.Header.Set("X-Beacon-CSRF", token)
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		response, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()
		wire, err := io.ReadAll(io.LimitReader(response.Body, 2<<20))
		if err != nil {
			t.Fatal(err)
		}
		return response.StatusCode, wire
	}
	nonce := func() string {
		t.Helper()
		code, wire := request("GET", "/_beacon/api/status", "", "", nil)
		var status struct {
			Token string `json:"csrf_token"`
		}
		if code != 200 || json.Unmarshal(wire, &status) != nil || status.Token == "" {
			t.Fatal("fresh UI status", code, string(wire))
		}
		return status.Token
	}
	oldToken := nonce()
	payload := []byte(`{"address_book":true,"passphrase":"public UI replacement fixture"}`)
	if code, _ := request("POST", "/_beacon/api/bundle/export", oldToken, "https://invalid.test", payload); code != 403 {
		t.Fatal("foreign origin admitted a job", code)
	}
	code, wire := request("POST", "/_beacon/api/bundle/export", oldToken, server.URL, payload)
	var accepted struct {
		ID string `json:"id"`
	}
	if code != 202 || json.Unmarshal(wire, &accepted) != nil {
		t.Fatal("admission", code, string(wire))
	}
	awaitBundleJob(t, fixture.Runtime, accepted.ID)
	if err := fixture.Services().Stop("ui"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return fixture.Services().Snapshot()["ui"].State == "stopped" })
	if code, _ := request("GET", "/_beacon/api/bundle/jobs/"+accepted.ID, "", "", nil); code != 200 {
		t.Fatal("root status depended on UI", code)
	}
	if code, _ := request("GET", "/_beacon/api/bundle/jobs/"+accepted.ID+"/chunk?offset=0&size=1", "", "", nil); code != 200 {
		t.Fatal("root read depended on UI", code)
	}
	if code, _ := request("POST", "/_beacon/api/bundle/export", oldToken, server.URL, payload); code != 503 {
		t.Fatal("stopped UI admitted mutation", code)
	}
	if err := fixture.Services().Start("ui"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, fixture.Ready)
	if fresh := nonce(); fresh == oldToken {
		t.Fatal("UI replacement reused its predecessor nonce")
	}
	if code, _ := request("POST", "/_beacon/api/bundle/export", oldToken, server.URL, payload); code != 403 {
		t.Fatal("retired UI nonce admitted a job", code)
	}
	if err := fixture.UpdateConfiguration(scanner.Options{Registered: []string{filepath.Dir(fixture.directory)}}, "", "", "", 8200, 8210); err == nil {
		t.Fatal("configuration exposed private bundle state")
	}
	if code, _ := request("GET", "/_beacon/api/bundle/jobs/"+accepted.ID, "", "", nil); code != 200 {
		t.Fatal("refused configuration lost the job", code)
	}
}

func TestBundleHTTPCancellationRetainsAdmissionUntilTheWorkerActuallyJoins(t *testing.T) {
	node := newOfflineIntegrationNode(t)
	blocked := &blockedBundleOwner{entered: make(chan struct{}), canceled: make(chan struct{}), release: make(chan struct{})}
	r, err := NewRuntime(RuntimeOptions{
		Sites:   func(context.Context) (SitesResources, error) { return SitesResources{}, nil },
		Bundles: &BundleOptions{Identity: node.id, Directory: filepath.Join(filepath.Dir(node.path), "offline"), Events: blocked, SiteFolders: func() ([]string, error) { return nil, nil }},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()
	released := false
	defer func() {
		if !released {
			close(blocked.release)
		}
	}()
	waitFor(t, r.Ready)
	call := func(method, path string, body []byte) *httptest.ResponseRecorder {
		t.Helper()
		var status struct {
			Token string `json:"csrf_token"`
		}
		if err := json.Unmarshal(runtimeRequest(r, "/_beacon/api/status").Body.Bytes(), &status); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequestWithContext(t.Context(), method, "http://beacon.test"+path, bytes.NewReader(body))
		req.RemoteAddr = "127.0.0.1:1"
		req.Header.Set("X-Beacon-Operator", r.OperatorToken())
		req.Header.Set("X-Beacon-CSRF", status.Token)
		req.Header.Set("Origin", "http://beacon.test")
		response := httptest.NewRecorder()
		r.Handler().ServeHTTP(response, req)
		return response
	}
	payload := []byte(`{"messages":true,"passphrase":"public joined cancellation fixture"}`)
	response := call("POST", "/_beacon/api/bundle/export", payload)
	var accepted struct {
		ID string `json:"id"`
	}
	if response.Code != 202 || json.Unmarshal(response.Body.Bytes(), &accepted) != nil || accepted.ID == "" {
		t.Fatal("job admission", response.Code, response.Body.String())
	}
	select {
	case <-blocked.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("admitted owner did not start")
	}
	if response := call("POST", "/_beacon/api/bundle/export", payload); response.Code != 409 {
		t.Fatal("active worker lost admission", response.Code)
	}
	cancelBody, err := json.Marshal(map[string]string{"id": accepted.ID})
	if err != nil {
		t.Fatal(err)
	}
	if response := call("POST", "/_beacon/api/bundle/cancel", cancelBody); response.Code != 202 {
		t.Fatal("cancellation request", response.Code)
	}
	select {
	case <-blocked.canceled:
	case <-time.After(5 * time.Second):
		t.Fatal("cancel did not reach the owner")
	}
	response = call("GET", "/_beacon/api/bundle/jobs/"+accepted.ID, nil)
	var status BundleJobStatus
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &status) != nil || status.State != "canceling" {
		t.Fatal("cancel fabricated a joined terminal state", response.Code, response.Body.String())
	}
	if response := call("POST", "/_beacon/api/bundle/export", payload); response.Code != 409 {
		t.Fatal("canceling worker released admission", response.Code)
	}
	close(blocked.release)
	released = true
	if status := awaitBundleTerminal(t, r, accepted.ID); status.State != "canceled" {
		t.Fatal("released canceled worker", status.State)
	}
}
