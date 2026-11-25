package server

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/sites/app"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	"github.com/tanzir71/beacon/internal/sites/supervisor"
	"github.com/tanzir71/beacon/internal/sites/watcher"
)

func TestConstructorFailureJoinsAcquiredManager(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "index.html"), []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(state, 0700); err != nil {
		t.Fatal(err)
	}
	var want error
	var manager *supervisor.Manager
	server, err := newWithManager(Options{
		Scanner: scanner.Options{Registered: []string{root}}, IndexPath: filepath.Join(state, "index.json"),
	}, func(options supervisor.Options) *supervisor.Manager {
		manager = supervisor.NewManager(options)
		// Break service-owned state after preferences and the manager are acquired.
		// An ordinary site handler error is now isolated instead of constructor-fatal.
		if err := os.Remove(state); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(state, []byte("not a state directory"), 0600); err != nil {
			t.Fatal(err)
		}
		var pathError *os.PathError
		if err := os.MkdirAll(state, 0700); !errors.As(err, &pathError) {
			t.Fatalf("state failure was not a filesystem error: %v", err)
		}
		want = pathError.Err
		return manager
	})
	if manager == nil {
		t.Fatal("constructor failed before acquiring its manager")
	}
	t.Cleanup(func() {
		if err := manager.Close(); err != nil {
			t.Error(err)
		}
	})
	if server != nil || !errors.Is(err, want) {
		t.Fatalf("constructor = %v, %v; want nil and original failure", server, err)
	}
	select {
	case failure, open := <-manager.NotificationErrors():
		if open || failure != nil {
			t.Fatalf("unexpected notification failure after rollback: %v, open=%v", failure, open)
		}
	default:
		t.Fatal("constructor returned before joining its acquired manager")
	}
}

func TestServerCloseCancelsStartupBeforeJoiningWatcher(t *testing.T) {
	manager := supervisor.NewManager(supervisor.Options{})
	entered := make(chan struct{})
	var once sync.Once
	application := app.App{Path: t.TempDir(), Slug: "lazy-fixture"}
	liveWatcher, err := watcher.New(watcher.Options{
		ReconcileInterval: time.Millisecond,
		Reconcile: func() error {
			once.Do(func() { close(entered) })
			ticker := time.NewTicker(time.Millisecond)
			defer ticker.Stop()
			for {
				if _, err := manager.Handler(application); err != nil {
					return nil
				}
				<-ticker.C
			}
		},
	})
	if err != nil {
		if closeErr := manager.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		t.Fatal(err)
	}
	server := &Server{supervisor: manager, watcher: liveWatcher}
	closed := make(chan struct{})
	t.Cleanup(func() {
		manager.Cancel()
		if err := server.Close(); err != nil {
			t.Error(err)
		}
		select {
		case <-closed:
		case <-time.After(5 * time.Second):
			t.Error("server shutdown did not finish")
		}
	})
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("watcher did not enter its reconciliation")
	}
	go func() {
		defer close(closed)
		if err := server.Close(); err != nil {
			t.Errorf("close server: %v", err)
		}
	}()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("server waited for reconciliation before sending startup cancellation")
	}
}
