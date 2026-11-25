package app

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/sites/scanner"
	beaconr "github.com/tanzir71/beacon/internal/sites/server"
)

func TestApplicationContainsUninspectableRootAndKeepsLiveUpdates(t *testing.T) {
	parent, healthy := t.TempDir(), t.TempDir()
	broken := filepath.Join(parent, "loop")
	if err := os.Symlink("loop", broken); err != nil {
		t.Skipf("self-referencing symlink is unavailable: %v", err)
	}
	if err := os.WriteFile(filepath.Join(healthy, "healthy.html"), []byte("healthy"), 0600); err != nil {
		t.Fatal(err)
	}
	runtime, err := NewRuntime(RuntimeOptions{Sites: func(context.Context) (SitesResources, error) {
		return SitesResources{Options: beaconr.Options{Scanner: scanner.Options{Roots: []string{broken, healthy}}}}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := runtime.Close(); err != nil {
			t.Error(err)
		}
	})
	waitFor(t, runtime.StartupReady)
	if response := runtimeRequest(runtime, "/healthy/"); response.Code != http.StatusOK || response.Body.String() != "healthy" {
		t.Fatalf("bad root took healthy Sites down: %d %q, services=%+v", response.Code, response.Body.String(), runtime.Services().Snapshot())
	}
	if response := runtimeRequest(runtime, "/_beacon/api/status"); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "loop") {
		t.Fatalf("root warning missing from operator status: %d %s", response.Code, response.Body.String())
	}
	if err := os.WriteFile(filepath.Join(healthy, "new.html"), []byte("live update"), 0600); err != nil {
		t.Fatal(err)
	}
	deadline := time.NewTimer(2 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for {
		response := runtimeRequest(runtime, "/new/")
		if response.Code == http.StatusOK && response.Body.String() == "live update" && len(runtimeEntries(t, runtime)) == 2 {
			break
		}
		select {
		case <-deadline.C:
			t.Fatalf("healthy root lost live updates: %d %s", response.Code, response.Body.String())
		case <-ticker.C:
		}
	}
	if state := runtime.Services().Snapshot()["sites"]; state.Failures != 0 || state.State != "running" {
		t.Fatalf("bad watch root restarted Sites: %+v", state)
	}
}
