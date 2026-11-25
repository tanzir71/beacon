package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/platform/state"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

func TestAcquiredPortWarningLocalizesLiveAndStoppedCLI(t *testing.T) {
	// A real occupied preference forces Acquire's fallback without assuming any
	// particular port in the platform's fallback ladder is available.
	var listen net.ListenConfig
	busy, err := listen.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = busy.Close() }()
	_, portText, err := net.SplitHostPort(busy.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	configuration := config.Default()
	configuration.Server.HTTPPort, err = strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	fixtureRoot, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = fixtureRoot.Close() }()
	statePath := filepath.Join(directory, "state.json")
	listener, err := acquireMainListener(t.Context(), "", "127.0.0.1", statePath, configuration)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	persisted, err := state.Load(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if len(persisted.Warnings) != 1 || persisted.Warnings[0].Copy.Key != "notice.portFallback" {
		t.Fatalf("Acquire lost structured warning: %#v", persisted)
	}
	before, err := fixtureRoot.ReadFile("state.json")
	if err != nil {
		t.Fatal(err)
	}
	handler, err := dashboard.NewWithOptions(nil, dashboard.Options{Warnings: []i18n.Notice{i18n.ErrorNotice(i18n.Errorf("runtime.errorPrepareOptionalAddons", errors.New("raw %v {0} বাংলা")))}})
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 3 * time.Second}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	stopped := false
	stop := func() {
		if stopped {
			return
		}
		stopped = true
		if err := server.Close(); err != nil {
			t.Error(err)
		}
		if err := <-done; !errors.Is(err, http.ErrServerClosed) {
			t.Errorf("server exit: %v", err)
		}
	}
	t.Cleanup(stop)
	for _, running := range []bool{true, false} {
		if !running {
			stop()
		}
		for _, language := range []string{"bn-Latn", "en", "bn-Latn"} {
			var output, diagnostic bytes.Buffer
			stdout := commandOutput{Writer: &output, language: language}
			stderr := commandOutput{Writer: &diagnostic, language: language}
			if code := statusCommand([]string{"--state", statePath}, stdout, stderr); code != 0 {
				t.Fatalf("status=%d: %s", code, &diagnostic)
			}
			var payload struct {
				Running  bool            `json:"running"`
				Warnings []state.Warning `json:"warnings"`
			}
			if err := json.Unmarshal(output.Bytes(), &payload); err != nil {
				t.Fatal(err)
			}
			if payload.Running != running || len(payload.Warnings) == 0 {
				t.Fatalf("status: %s", &output)
			}
			want := persisted.Warnings[0].Localize(language)
			if language != "en" && !strings.Contains(want, "paoa jacche na") {
				t.Fatalf("untranslated warning: %q", want)
			}
			if payload.Warnings[0].Code != "port_fallback" || payload.Warnings[0].Message != want {
				t.Fatalf("status warning: %#v, want %q", payload.Warnings, want)
			}
			if running && (len(payload.Warnings) != 2 || !strings.Contains(payload.Warnings[1].Message, "raw %v {0} বাংলা")) {
				t.Fatalf("runtime warning lost data: %#v", payload.Warnings)
			}
			if running && language != "en" && !strings.Contains(payload.Warnings[1].Message, "baroti add-on") {
				t.Fatalf("runtime warning lost language: %#v", payload.Warnings)
			}
		}
	}
	after, err := fixtureRoot.ReadFile("state.json")
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("status rewrote state: %v", err)
	}
}
