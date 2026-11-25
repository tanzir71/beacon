// Package watcher turns filesystem notifications into debounced reconcile calls.
package watcher

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/tanzir71/beacon/internal/i18n"
)

const (
	defaultDebounce          = 500 * time.Millisecond
	defaultReconcileInterval = 30 * time.Second
	defaultMaximumDepth      = 3
	defaultWatchesPerApp     = 256
)

var ignoredDirectories = map[string]struct{}{
	".git":         {},
	".venv":        {},
	"__pycache__":  {},
	"dist":         {},
	"node_modules": {},
	"vendor":       {},
	"venv":         {},
}

// Options controls live filesystem reconciliation.
type Options struct {
	Roots             []string
	Debounce          time.Duration
	ReconcileInterval time.Duration
	MaximumDepth      int
	WatchesPerApp     int
	Reconcile         func() error
}

// Diagnostics describes observed watcher work without changing its scheduling.
type Diagnostics struct {
	Events                uint64
	NativeErrors          uint64
	DebounceResets        uint64
	DebouncePending       bool
	LastEvent             string
	LastDebounceAt        time.Time
	ReconcilesStarted     uint64
	ReconcilesCompleted   uint64
	ReconcileRunning      bool
	ReconcileStartedAt    time.Time
	LastReconcileDuration time.Duration
	LastNativeError       string
	LastReconcileError    string
	LastRefreshError      string
	Stopped               bool
}

// Watcher owns one native watcher and its reconciliation goroutine.
type Watcher struct {
	native        *fsnotify.Watcher
	options       Options
	roots         []string
	watched       map[string]struct{}
	done          chan struct{}
	closed        chan struct{}
	once          sync.Once
	diagnosticsMu sync.Mutex
	diagnostics   Diagnostics
}

// New starts watching all existing configured roots.
func New(options Options) (*Watcher, error) {
	if options.Reconcile == nil {
		return nil, i18n.Errorf("platform.errorWatcherReconcileCallbackIsRequired")
	}
	if options.Debounce <= 0 {
		options.Debounce = defaultDebounce
	}
	if options.ReconcileInterval <= 0 {
		options.ReconcileInterval = defaultReconcileInterval
	}
	if options.MaximumDepth <= 0 {
		options.MaximumDepth = defaultMaximumDepth
	}
	if options.WatchesPerApp <= 0 {
		options.WatchesPerApp = defaultWatchesPerApp
	}

	native, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	watcher := &Watcher{
		native:  native,
		options: options,
		watched: make(map[string]struct{}),
		done:    make(chan struct{}),
		closed:  make(chan struct{}),
	}
	for _, configuredRoot := range options.Roots {
		root, absoluteErr := filepath.Abs(configuredRoot)
		if absoluteErr != nil {
			_ = native.Close()
			return nil, absoluteErr
		}
		watcher.roots = append(watcher.roots, filepath.Clean(root))
	}
	if err := watcher.refreshWatches(); err != nil {
		watcher.diagnostics.LastRefreshError = err.Error()
	}
	go watcher.run()
	return watcher, nil
}

// Close stops native watching and waits for the reconciliation goroutine.
func (watcher *Watcher) Close() error {
	watcher.once.Do(func() {
		close(watcher.done)
	})
	<-watcher.closed
	return nil
}

// Diagnostics returns a consistent copy suitable for failure reports.
func (watcher *Watcher) Diagnostics() Diagnostics {
	watcher.diagnosticsMu.Lock()
	defer watcher.diagnosticsMu.Unlock()
	return watcher.diagnostics
}

func (watcher *Watcher) recordDebounce(event string, nativeError error) {
	watcher.diagnosticsMu.Lock()
	defer watcher.diagnosticsMu.Unlock()
	if event != "" {
		watcher.diagnostics.Events++
		watcher.diagnostics.LastEvent = event
	}
	if nativeError != nil {
		watcher.diagnostics.NativeErrors++
		watcher.diagnostics.LastNativeError = nativeError.Error()
	}
	watcher.diagnostics.DebounceResets++
	watcher.diagnostics.DebouncePending = true
	watcher.diagnostics.LastDebounceAt = time.Now()
}

func (watcher *Watcher) run() {
	defer close(watcher.closed)
	defer func() {
		_ = watcher.native.Close()
	}()
	defer func() {
		watcher.diagnosticsMu.Lock()
		watcher.diagnostics.Stopped = true
		watcher.diagnosticsMu.Unlock()
	}()

	ticker := time.NewTicker(watcher.options.ReconcileInterval)
	defer ticker.Stop()
	var debounce *time.Timer
	var debounceChannel <-chan time.Time
	stopDebounce := func() {
		if debounce != nil && !debounce.Stop() {
			select {
			case <-debounce.C:
			default:
			}
		}
	}
	defer stopDebounce()

	for {
		select {
		case <-watcher.done:
			return
		case err, open := <-watcher.native.Errors:
			if !open {
				return
			}
			watcher.recordDebounce("", err)
			debounce, debounceChannel = resetTimer(debounce, watcher.options.Debounce)
		case event, open := <-watcher.native.Events:
			if !open {
				return
			}
			if event.Op&(fsnotify.Create|fsnotify.Write|fsnotify.Remove|fsnotify.Rename) == 0 {
				continue
			}
			watcher.recordDebounce(event.String(), nil)
			debounce, debounceChannel = resetTimer(debounce, watcher.options.Debounce)
		case <-debounceChannel:
			debounceChannel = nil
			watcher.diagnosticsMu.Lock()
			watcher.diagnostics.DebouncePending = false
			watcher.diagnosticsMu.Unlock()
			watcher.reconcile()
		case <-ticker.C:
			watcher.reconcile()
		}
	}
}

func resetTimer(timer *time.Timer, duration time.Duration) (*time.Timer, <-chan time.Time) {
	if timer == nil {
		timer = time.NewTimer(duration)
		return timer, timer.C
	}
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
	timer.Reset(duration)
	return timer, timer.C
}

func (watcher *Watcher) reconcile() {
	started := time.Now()
	watcher.diagnosticsMu.Lock()
	watcher.diagnostics.ReconcilesStarted++
	watcher.diagnostics.ReconcileRunning = true
	watcher.diagnostics.ReconcileStartedAt = started
	watcher.diagnosticsMu.Unlock()
	var reconcileError, refreshError string
	if err := watcher.options.Reconcile(); err != nil {
		reconcileError = err.Error()
	} else if err := watcher.refreshWatches(); err != nil {
		refreshError = err.Error()
	}
	watcher.diagnosticsMu.Lock()
	watcher.diagnostics.ReconcilesCompleted++
	watcher.diagnostics.ReconcileRunning = false
	watcher.diagnostics.LastReconcileDuration = time.Since(started)
	watcher.diagnostics.LastReconcileError = reconcileError
	watcher.diagnostics.LastRefreshError = refreshError
	watcher.diagnosticsMu.Unlock()
}

func (watcher *Watcher) refreshWatches() error {
	var failures error
	for _, root := range watcher.roots {
		if err := watcher.refreshRoot(root); err != nil {
			failures = i18n.Join(failures, i18n.Errorf("platform.errorWatchAppsFolder", root, err))
		}
	}
	return failures
}

func (watcher *Watcher) refreshRoot(root string) error {
	info, err := os.Stat(root)
	if errors.Is(err, os.ErrNotExist) {
		ancestor, ancestorErr := nearestExistingDirectory(root)
		if ancestorErr != nil {
			return ancestorErr
		}
		if ancestor != "" {
			return watcher.add(ancestor)
		}
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return nil
	}
	if err := watcher.add(root); err != nil {
		return err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	var failures error
	for _, entry := range entries {
		if !entry.IsDir() || ignoredDirectory(entry.Name()) {
			continue
		}
		if err := watcher.addAppTree(filepath.Join(root, entry.Name())); err != nil {
			failures = i18n.Join(failures, err)
		}
	}
	return failures
}

func (watcher *Watcher) addAppTree(appRoot string) error {
	watchCount := 0
	var failures error
	err := filepath.WalkDir(appRoot, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			failures = i18n.Join(failures, walkErr)
			if entry != nil && entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.IsDir() {
			return nil
		}
		if path != appRoot && ignoredDirectory(entry.Name()) {
			return filepath.SkipDir
		}
		relative, err := filepath.Rel(appRoot, path)
		if err != nil {
			return err
		}
		depth := 0
		if relative != "." {
			depth = strings.Count(filepath.ToSlash(relative), "/") + 1
		}
		if depth > watcher.options.MaximumDepth {
			return filepath.SkipDir
		}
		if watchCount >= watcher.options.WatchesPerApp {
			return filepath.SkipDir
		}
		if err := watcher.add(path); err != nil {
			failures = i18n.Join(failures, i18n.Errorf("platform.errorWatchSiteDirectory", path, err))
			return filepath.SkipDir
		}
		watchCount++
		return nil
	})
	return i18n.Join(failures, err)
}

func (watcher *Watcher) add(path string) error {
	clean := filepath.Clean(path)
	if _, exists := watcher.watched[clean]; exists {
		return nil
	}
	if err := watcher.native.Add(clean); err != nil {
		return err
	}
	watcher.watched[clean] = struct{}{}
	return nil
}

func ignoredDirectory(name string) bool {
	if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
		return true
	}
	_, ignored := ignoredDirectories[strings.ToLower(name)]
	return ignored
}

func nearestExistingDirectory(path string) (string, error) {
	candidate := filepath.Dir(filepath.Clean(path))
	for {
		info, err := os.Stat(candidate)
		switch {
		case err == nil && info.IsDir():
			return candidate, nil
		case err == nil:
			return "", nil
		case !errors.Is(err, os.ErrNotExist):
			return "", err
		}
		parent := filepath.Dir(candidate)
		if parent == candidate {
			return "", nil
		}
		candidate = parent
	}
}
