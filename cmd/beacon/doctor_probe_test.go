package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	application "github.com/tanzir71/beacon/internal/app"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/platform/doctor"
	"github.com/tanzir71/beacon/internal/platform/state"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	beaconr "github.com/tanzir71/beacon/internal/sites/server"
)

func TestDoctorReadsRealApplicationServiceStates(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	root := t.TempDir()
	runtime, err := application.NewRuntime(application.RuntimeOptions{Sites: func(context.Context) (application.SitesResources, error) {
		return application.SitesResources{Options: beaconr.Options{Scanner: scanner.Options{Roots: []string{root}}}}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := runtime.Close(); err != nil {
			t.Error(err)
		}
	})
	server := httptest.NewServer(runtime.Handler())
	t.Cleanup(server.Close)
	path := areaTestState(t, server)
	waitMessaging(ctx, t, func() bool {
		for _, status := range runtime.Services().Snapshot() {
			if status.State != "running" {
				return false
			}
		}
		return true
	})
	statuses, err := localDoctorServices(path, "bn")
	if err != nil || len(statuses) != 4 {
		t.Fatalf("real application service probe: %d states, %v", len(statuses), err)
	}
	if err := runtime.Services().Stop("links"); err != nil {
		t.Fatal(err)
	}
	waitMessaging(ctx, t, func() bool { return runtime.Services().Snapshot()["links"].State == "stopped" })
	statuses, err = localDoctorServices(path, "bn")
	if err != nil || statuses["links"].Enabled || statuses["links"].State != "stopped" || statuses["events"].State != "running" {
		t.Fatalf("doctor lost independent lifecycle facts: %#v %v", statuses, err)
	}
	configuration := config.Default()
	configPath := filepath.Join(t.TempDir(), "config.toml")
	if err := config.Save(configPath, configuration); err != nil {
		t.Fatal(err)
	}
	probes := doctor.Probes{
		OS: "linux", LookPath: func(name string) (string, error) { return "/tools/" + name, nil },
		RunCommand: func(string, ...string) ([]byte, error) { return nil, nil }, ProbeMDNS: func() error { return nil },
		AutostartEnabled: func() (bool, error) { return false, nil },
	}
	var out, diagnostic bytes.Buffer
	output := commandOutput{Writer: &out, language: "bn"}
	errors := commandOutput{Writer: &diagnostic, language: "bn"}
	if code := doctorCommandWithProbes([]string{"--config", configPath, "--state", path}, output, errors, "", probes); code != 0 {
		t.Fatalf("localized real service report exit=%d diagnostic=%q", code, &diagnostic)
	}
	for _, required := range []string{"[THIK] Site-er service: cholchhe", "[DEKHUN] Jogajoger service: bondho kora ache", "[THIK] Message-er service: cholchhe", "[THIK] Pordar service: cholchhe"} {
		if !strings.Contains(out.String(), required) {
			t.Errorf("localized report lacks %q", required)
		}
	}
}

func TestDoctorProbeRefusesRedirectAndDoesNotInitializeCredentials(t *testing.T) {
	t.Parallel()
	var outside, requests atomic.Int32
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { outside.Add(1); w.WriteHeader(http.StatusNoContent) }))
	defer receiver.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Header.Get("Accept-Language") != "bn-Latn" {
			t.Errorf("doctor request language = %q", r.Header.Get("Accept-Language"))
		}
		http.Redirect(w, r, receiver.URL, http.StatusFound)
	}))
	defer server.Close()
	path := areaTestState(t, server)
	if _, err := localDoctorServices(path, "bn"); err == nil || outside.Load() != 0 || requests.Load() != 1 {
		t.Fatal("doctor followed a redirect beyond the recorded root")
	}
	snapshot, err := state.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	snapshot.OperatorCredential = "test missing-key credential"
	if err := state.Save(path, snapshot); err != nil {
		t.Fatal(err)
	}
	if _, err := localDoctorServices(path, "bn"); err == nil || requests.Load() != 1 {
		t.Fatal("doctor initialized a missing identity or contacted the server without its stored credential")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), "identity.key")); !os.IsNotExist(err) {
		t.Fatalf("doctor created an identity: %v", err)
	}
}
