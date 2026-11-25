package watcher

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWatchRefreshContainsBadRootAndRecovers(t *testing.T) {
	parent, healthy := t.TempDir(), t.TempDir()
	broken := filepath.Join(parent, "loop")
	if err := os.Symlink("loop", broken); err != nil {
		t.Skipf("self-referencing symlink is unavailable: %v", err)
	}
	live, err := New(Options{
		Roots: []string{broken, healthy}, Reconcile: func() error { return nil },
		Debounce: 10 * time.Millisecond, ReconcileInterval: 20 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("one bad root prevented all native watching: %v", err)
	}
	t.Cleanup(func() {
		if err := live.Close(); err != nil {
			t.Error(err)
		}
	})
	if diagnostics := live.Diagnostics(); !strings.Contains(diagnostics.LastRefreshError, broken) {
		t.Fatalf("watch degradation was hidden: %+v", diagnostics)
	}
	if err := os.WriteFile(filepath.Join(healthy, "healthy.html"), []byte("healthy"), 0600); err != nil {
		t.Fatal(err)
	}
	waitWatchCondition(t, func() bool { return live.Diagnostics().Events > 0 })
	if err := os.Remove(broken); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(broken, 0700); err != nil {
		t.Fatal(err)
	}
	waitWatchCondition(t, func() bool { return live.Diagnostics().LastRefreshError == "" })
	if err := os.WriteFile(filepath.Join(broken, "restored.html"), []byte("restored"), 0600); err != nil {
		t.Fatal(err)
	}
	waitWatchCondition(t, func() bool {
		return strings.Contains(live.Diagnostics().LastEvent, "restored.html")
	})
}

func TestWatchRefreshContainsUnreadableSubtree(t *testing.T) {
	root := t.TempDir()
	denied := filepath.Join(root, "a-broken", "a-denied")
	sibling := filepath.Join(root, "a-broken", "z-sibling")
	healthy := filepath.Join(root, "z-healthy")
	for _, path := range []string{denied, sibling, healthy} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(denied, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// #nosec G302 -- this test-owned directory needs owner search permission for cleanup.
		_ = os.Chmod(denied, 0700)
	})
	if _, err := os.ReadDir(denied); err == nil {
		t.Skip("this account can read mode-000 directories; run as an unprivileged account")
	} else if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("expected a real permission denial: %v", err)
	}
	live, err := New(Options{
		Roots: []string{root}, Reconcile: func() error { return nil },
		Debounce: 10 * time.Millisecond, ReconcileInterval: 20 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("one unreadable subtree prevented native watching: %v", err)
	}
	t.Cleanup(func() {
		if err := live.Close(); err != nil {
			t.Error(err)
		}
	})
	if diagnostics := live.Diagnostics(); !strings.Contains(diagnostics.LastRefreshError, denied) {
		t.Fatalf("subtree permission failure was hidden: %+v", diagnostics)
	}
	assertNativeEvent := func(directory, name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(directory, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
		waitWatchCondition(t, func() bool { return strings.Contains(live.Diagnostics().LastEvent, name) })
	}
	assertNativeEvent(healthy, "healthy.html")
	assertNativeEvent(sibling, "sibling.html")
	// #nosec G302 -- restore owner search permission on this test-owned directory.
	if err := os.Chmod(denied, 0700); err != nil {
		t.Fatal(err)
	}
	waitWatchCondition(t, func() bool { return live.Diagnostics().LastRefreshError == "" })
	assertNativeEvent(denied, "restored.html")
}

func waitWatchCondition(t *testing.T, ready func() bool) {
	t.Helper()
	deadline := time.NewTimer(2 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for !ready() {
		select {
		case <-deadline.C:
			t.Fatal("native watch condition did not settle within two seconds")
		case <-ticker.C:
		}
	}
}
