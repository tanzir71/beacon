package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/tanzir71/beacon/internal/bundle"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

type countedBundleInput struct {
	reader io.Reader
	bytes  int
}

func TestBundleCLICancelUsesFreshNonceAndReportsUnjoinedState(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	var ui http.Handler
	var mu sync.Mutex
	canceled := 0
	status := map[string]any{"id": id, "operation": "export", "state": "running", "phase": "snapshot", "result": map[string]any{}}
	newUI := func() {
		next, err := dashboard.NewWithOptions(nil, dashboard.Options{Bundles: dashboard.BundleActions{Cancel: func(_ context.Context, got string) error {
			if got != id {
				t.Error("wrong job canceled", got)
			}
			mu.Lock()
			defer mu.Unlock()
			canceled++
			status["state"] = "canceling"
			return nil
		}}})
		if err != nil {
			t.Fatal(err)
		}
		mu.Lock()
		ui = next
		mu.Unlock()
	}
	newUI()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/_beacon/api/bundle/jobs/") {
			mu.Lock()
			snapshot := make(map[string]any, len(status))
			for key, value := range status {
				snapshot[key] = value
			}
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(snapshot)
			return
		}
		mu.Lock()
		current := ui
		mu.Unlock()
		current.ServeHTTP(w, r)
	}))
	defer server.Close()
	state := areaTestState(t, server)
	for range 2 {
		newUI() // The prior invocation's nonce is invalid for each new mutation.
		var out, diagnostic bytes.Buffer
		if code := bundleCommandWithInput(t.Context(), []string{"cancel", "--state", state}, nil, &out, &diagnostic); code != 0 {
			t.Fatal("CLI cancel", code, diagnostic.String())
		}
		var got bundleCommandStatus
		if json.Unmarshal(out.Bytes(), &got) != nil || got.ID != id || got.State != "canceling" {
			t.Fatal("cancel claimed worker completion", out.String())
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if canceled != 2 {
		t.Fatal("fresh mutations were not dispatched", canceled)
	}
}

func (r *countedBundleInput) Read(data []byte) (int, error) {
	n, err := r.reader.Read(data)
	r.bytes += n
	return n, err
}

func TestBundleCLIReadsBoundedExactPassphraseBytesWithoutEcho(t *testing.T) {
	oversized := &countedBundleInput{reader: strings.NewReader(strings.Repeat("x", 1<<20))}
	if _, err := readBundlePassphrase(oversized); err == nil || oversized.bytes > bundle.MaxPassphraseBytes+1 {
		t.Fatal("stdin was not bounded before validation", oversized.bytes, err)
	}
	for _, input := range []string{"public exact stdin fixture", "  public whitespace fixture  \n", strings.Repeat("a", bundle.MaxPassphraseBytes)} {
		got, err := readBundlePassphrase(strings.NewReader(input))
		if err != nil || got != input {
			t.Fatal("stdin bytes changed", len(got), err)
		}
	}
	for _, input := range []string{"", "short", string([]byte{0xff}), strings.Repeat("z", bundle.MaxPassphraseBytes+1)} {
		if _, err := readBundlePassphrase(strings.NewReader(input)); err == nil {
			t.Fatal("invalid stdin accepted", len(input))
		}
	}
	const private = "this private command-line value must never be echoed 235789"
	for _, option := range []string{"--passphrase=" + private, "--passphrase", "--password"} {
		var output, diagnostic bytes.Buffer
		code := bundleCommandWithInput(context.Background(), []string{"export", "transfer.age", option, private}, strings.NewReader(private), &output, &diagnostic)
		if code != 2 || strings.Contains(output.String()+diagnostic.String(), private) {
			t.Fatal("unsafe option reached secret input or output", code, diagnostic.String())
		}
	}
}

func TestBundleDispatcherProvidesBothLanguageHelpWithoutReadingStdin(t *testing.T) {
	for _, language := range []string{"en", "bn-Latn"} {
		var output, diagnostic bytes.Buffer
		if code := run([]string{"--lang", language, "bundle", "--help"}, &output, &diagnostic); code != 0 {
			t.Fatal("bundle dispatcher", language, code, diagnostic.String())
		}
		for _, word := range []string{"export", "import", "--passphrase-stdin", "--state"} {
			if !strings.Contains(output.String(), word) {
				t.Fatal("missing bundle help", language, word)
			}
		}
	}
}
