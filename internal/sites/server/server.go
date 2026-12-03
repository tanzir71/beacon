// Package server composes scanning, static handlers, and the atomic router.
package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/discovery"
	"github.com/tanzir71/beacon/internal/sites/app"
	"github.com/tanzir71/beacon/internal/sites/indexer"
	"github.com/tanzir71/beacon/internal/sites/router"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	staticserver "github.com/tanzir71/beacon/internal/sites/static"
	"github.com/tanzir71/beacon/internal/sites/supervisor"
	"github.com/tanzir71/beacon/internal/sites/watcher"
	"github.com/tanzir71/beacon/internal/ui"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

type snapshot struct {
	scan   scanner.Result
	mounts map[string]router.Mount
}

type liveServerConfig struct {
	pinToRoot string
}

// Server keeps immutable scan and handler snapshots behind atomic swaps.
type Server struct {
	router        *router.Router
	http          http.Handler
	snapshot      atomic.Pointer[snapshot]
	watcher       *watcher.Watcher
	options       Options
	reconcileMu   sync.Mutex
	rebuilds      atomic.Uint64
	events        *eventHub
	supervisor    *supervisor.Manager
	view          *ui.SiteView
	liveConfig    atomic.Pointer[liveServerConfig]
	activityMu    sync.Mutex
	activityWG    sync.WaitGroup
	closing       bool
	logClients    chan struct{}
	cancel        context.CancelFunc
	workers       sync.WaitGroup
	closeOnce     sync.Once
	closeErr      error
	failures      chan error
	lastFailure   atomic.Pointer[error]
	peerMu        sync.Mutex
	peerGrants    map[string]*peerSiteGrant
	squareGrants  map[string]*squareSiteGrant
	peerClosed    bool
	snapshotGate  chan struct{}
	snapshotBytes int64 // complete publication bytes, including manifests
	snapshotJobs  int
}

// Options configures scanning and optional machine-state persistence.
type Options struct {
	SnapshotIdentity     *identity.Identity
	SnapshotDirectory    string // dedicated private app state, never a source folder
	Scanner              scanner.Options
	IndexPath            string
	DashboardTitle       string
	DashboardTheme       string
	PinToRoot            string
	Supervisor           supervisor.Options
	AsyncCommandStart    bool
	Warnings             []i18n.Notice
	Discovery            func() discovery.Snapshot
	Funnel               *discovery.FunnelManager
	SetTailscaleServe    func(context.Context, bool) error
	LocalHTTPSStatus     func() dashboard.LocalHTTPSStatus
	SetLocalHTTPS        func(context.Context, bool) error
	SetLocalTrust        func(bool) error
	RootCertificate      func() ([]byte, error)
	DismissNetworkChange func() error
	PHPHandler           func(app.App) (http.Handler, error)
	Addons               func() []dashboard.AddonStatus
	ChangeAddon          func(context.Context, string, string) error
	RestartApp           func(context.Context, string) error
	OpenFolder           func(context.Context, string) error
	Update               func() dashboard.UpdateNotice
	// Publish transfers raw site data to an external UI owner. It must enqueue
	// without blocking or rendering. Nil preserves standalone server composition.
	Publish func(indexer.Snapshot)
}

// New scans the configured roots and registered apps, then mounts every app.
func New(options scanner.Options) (*Server, error) {
	return NewWithOptions(Options{Scanner: options})
}

// NewWithOptions creates a server and atomically persists its dashboard index when requested.
func NewWithOptions(options Options) (*Server, error) {
	return newWithManager(options, supervisor.NewManager)
}

func newWithManager(options Options, newManager func(supervisor.Options) *supervisor.Manager) (result *Server, err error) {
	supervisorOptions := options.Supervisor
	if options.IndexPath != "" {
		stateDirectory := filepath.Dir(options.IndexPath)
		if supervisorOptions.LogDirectory == "" {
			supervisorOptions.LogDirectory = filepath.Join(stateDirectory, "logs")
		}
		if supervisorOptions.PortPath == "" {
			supervisorOptions.PortPath = filepath.Join(stateDirectory, "ports.json")
		}
	}
	workerContext, cancelWorkers := context.WithCancel(context.Background())
	server := &Server{
		router:     router.New(nil),
		options:    options,
		events:     newEventHub(),
		logClients: make(chan struct{}, 64),
		cancel:     cancelWorkers, failures: make(chan error, 1),
		snapshotGate: make(chan struct{}, 1),
	}
	defer func() {
		if result == nil {
			err = errors.Join(err, server.Close())
		}
	}()
	if options.Publish == nil {
		view, err := ui.NewSiteView(options.IndexPath, server.events.publish)
		if err != nil {
			return nil, err
		}
		server.view = view
	}
	previousSupervisorChange := supervisorOptions.OnChange
	supervisorOptions.OnChange = func() {
		if previousSupervisorChange != nil {
			previousSupervisorChange()
		}
		_ = server.reconcile()
	}
	server.supervisor = newManager(supervisorOptions)
	server.liveConfig.Store(&liveServerConfig{pinToRoot: options.PinToRoot})
	handler := http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		const maximumRequestBody = 64 << 20
		if request.ContentLength > maximumRequestBody {
			writeControlError(response, request, "service.httpBodyLimit", http.StatusRequestEntityTooLarge)
			return
		}
		request.Body = http.MaxBytesReader(response, request.Body, maximumRequestBody)
		if request.URL.Path == "/_beacon/api/events" {
			server.events.serveHTTP(response, request)
			return
		}
		if strings.HasPrefix(request.URL.Path, "/_beacon/api/logs/") {
			server.serveCommandLogs(response, request)
			return
		}
		live := server.liveConfig.Load()
		pinToRoot := ""
		if live != nil {
			pinToRoot = live.pinToRoot
		}
		reservedDashboardPath := request.URL.Path == "/_beacon" || strings.HasPrefix(request.URL.Path, "/_beacon/")
		if pinToRoot != "" && request.URL.Path != "/" && !reservedDashboardPath && server.hasExplicitAppPath(request.URL.Path) {
			server.router.ServeHTTP(response, request)
			return
		}
		if pinToRoot != "" && !reservedDashboardPath {
			proxied := request.Clone(request.Context())
			proxied.URL.Path = "/" + pinToRoot + request.URL.Path
			proxied.URL.RawPath = ""
			if request.URL.Path == "/" {
				server.recordAppUseAsync(pinToRoot)
			}
			server.router.ServeHTTP(response, proxied)
			return
		}
		if request.URL.Path == "/" || strings.HasPrefix(request.URL.Path, "/_beacon/") {
			if server.view == nil {
				http.NotFound(response, request)
				return
			}
			server.view.ServeHTTP(response, request)
			return
		}
		if request.URL.Path == "/_beacon" {
			http.Redirect(response, request, "/_beacon/", http.StatusMovedPermanently)
			return
		}
		if server.view != nil {
			trimmed := strings.Trim(request.URL.Path, "/")
			if trimmed != "" && !strings.Contains(trimmed, "/") {
				server.recordAppUseAsync(trimmed)
			}
		}
		server.router.ServeHTTP(response, request)
	})
	server.http = handler
	if err := server.reconcile(); err != nil {
		return nil, err
	}
	liveWatcher, err := watcher.New(watcher.Options{
		Roots:     options.Scanner.Roots,
		Reconcile: server.reconcile,
	})
	if err != nil {
		return nil, err
	}
	server.watcher = liveWatcher
	server.workers.Go(func() {
		select {
		case <-workerContext.Done():
		case failure, open := <-server.supervisor.NotificationErrors():
			if workerContext.Err() == nil {
				if !open {
					failure = i18n.Errorf("inspection.errorNotificationWorkerStopped")
				}
				if failure != nil {
					server.reportFailure(failure)
				}
			}
		}
	})
	return server, nil
}

func (server *Server) hasExplicitAppPath(requestPath string) bool {
	trimmed := strings.TrimPrefix(requestPath, "/")
	slug, _, _ := strings.Cut(trimmed, "/")
	current := server.snapshot.Load()
	if current == nil {
		return false
	}
	for _, application := range current.scan.Apps {
		if application.Slug == slug {
			return true
		}
	}
	return false
}

// Handler returns the live HTTP handler.
func (server *Server) Handler() http.Handler {
	return server.http
}

// Scan returns the discovery snapshot used to build the current mount table.
func (server *Server) Scan() scanner.Result {
	current := server.snapshot.Load()
	if current == nil {
		return scanner.Result{}
	}
	return current.scan
}

// Close stops live filesystem watching.
func (server *Server) Close() error {
	server.closeOnce.Do(func() {
		server.peerMu.Lock()
		server.peerClosed = true
		for key, grant := range server.squareGrants {
			grant.cancel()
			delete(server.squareGrants, key)
		}
		for slug, grant := range server.peerGrants {
			grant.cancel()
			delete(server.peerGrants, slug)
		}
		server.peerMu.Unlock()
		server.activityMu.Lock()
		server.closing = true
		server.activityMu.Unlock()
		if server.cancel != nil {
			server.cancel()
		}
		if server.supervisor != nil {
			server.supervisor.Cancel()
		}
		server.activityWG.Wait()

		var closeErrors []error
		if server.watcher != nil {
			closeErrors = append(closeErrors, server.watcher.Close())
		}
		if server.supervisor != nil {
			closeErrors = append(closeErrors, server.supervisor.Close())
		}
		server.workers.Wait()
		if failure := server.lastFailure.Load(); failure != nil {
			closeErrors = append(closeErrors, *failure)
		}
		if server.failures != nil {
			close(server.failures)
		}
		server.closeErr = errors.Join(closeErrors...)
	})
	return server.closeErr
}

func (server *Server) recordAppUseAsync(slug string) {
	server.activityMu.Lock()
	if server.closing {
		server.activityMu.Unlock()
		return
	}
	server.activityWG.Add(1)
	server.activityMu.Unlock()
	go func() {
		defer server.activityWG.Done()
		server.recordAppUse(slug)
	}()
}

// RebuildCount returns the number of successfully published mount snapshots.
func (server *Server) RebuildCount() uint64 {
	return server.rebuilds.Load()
}

// WatcherDiagnostics exposes observed native work for local failure reports.
func (server *Server) WatcherDiagnostics() watcher.Diagnostics {
	if server.watcher == nil {
		return watcher.Diagnostics{}
	}
	return server.watcher.Diagnostics()
}

// CommandDiagnostics reports restart evidence without waiting on startup locks.
func (server *Server) CommandDiagnostics(slug string) supervisor.Diagnostics {
	if server.supervisor == nil {
		return supervisor.Diagnostics{}
	}
	return server.supervisor.Diagnostics(slug)
}

// ServiceErrors reports worker failures that the owning Sites Run must handle.
// Close also preserves notification failures in its returned error.
func (server *Server) ServiceErrors() <-chan error {
	return server.failures
}

func (server *Server) reportFailure(failure error) {
	server.lastFailure.Store(&failure)
	server.activityMu.Lock()
	defer server.activityMu.Unlock()
	if server.closing {
		return
	}
	select {
	case server.failures <- failure:
	default:
	}
}

func (server *Server) recordAppUse(slug string) {
	if server.view != nil {
		_ = server.view.Touch(slug)
	}
}

// Reconcile performs one full read-only scan and publishes the resulting routes.
func (server *Server) Reconcile() error {
	return server.reconcile()
}

// Restart restarts one hosted command without taking ownership of its UI.
func (server *Server) Restart(slug string) error {
	if err := server.supervisor.Restart(slug); err != nil {
		return err
	}
	return server.reconcile()
}

// UpdateConfiguration atomically publishes hot-reloadable scan and dashboard
// settings, then rebuilds the immutable routing snapshot.
func (server *Server) UpdateConfiguration(scannerOptions scanner.Options, title, theme, pinToRoot string, firstPort, lastPort int) error {
	server.reconcileMu.Lock()
	defer server.reconcileMu.Unlock()
	if err := validateNewRegistrations(server.options.Scanner.Registered, scannerOptions.Registered); err != nil {
		return err
	}
	previousScanner := server.options.Scanner
	previousTitle := server.options.DashboardTitle
	previousTheme := server.options.DashboardTheme
	previousPin := server.options.PinToRoot
	server.options.Scanner = scannerOptions
	server.options.DashboardTitle = title
	server.options.DashboardTheme = theme
	server.options.PinToRoot = pinToRoot
	server.liveConfig.Store(&liveServerConfig{pinToRoot: pinToRoot})
	previousFirst, previousLast := server.supervisor.SetPortRange(firstPort, lastPort)
	if err := server.reconcileLocked(); err != nil {
		server.options.Scanner = previousScanner
		server.options.DashboardTitle = previousTitle
		server.options.DashboardTheme = previousTheme
		server.options.PinToRoot = previousPin
		server.liveConfig.Store(&liveServerConfig{pinToRoot: previousPin})
		server.supervisor.SetPortRange(previousFirst, previousLast)
		return err
	}
	return nil
}

// Existing registrations can disappear between scans. A newly requested one
// must be inspectable before it can replace the last good configuration.
func validateNewRegistrations(previous, next []string) error {
	known := make(map[string]struct{}, len(previous))
	for _, path := range previous {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		known[absolute] = struct{}{}
	}
	var added []string
	for _, path := range next {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		if _, exists := known[absolute]; !exists {
			added = append(added, absolute)
		}
	}
	if len(added) == 0 {
		return nil
	}
	result, err := scanner.Scan(scanner.Options{Registered: added})
	if err != nil {
		return err
	}
	for _, warning := range result.Warnings {
		if warning.Code == "registered_unavailable" || warning.Code == "site_unavailable" {
			return i18n.Errorf("inspection.errorRegisterSite", warning)
		}
	}
	return nil
}

func (server *Server) reconcile() error {
	server.reconcileMu.Lock()
	defer server.reconcileMu.Unlock()
	return server.reconcileLocked()
}

func (server *Server) reconcileLocked() (err error) {
	defer func() {
		if failure := recover(); failure != nil {
			err = i18n.Errorf("inspection.errorReconciliationPanicked", failure)
			server.reportFailure(err)
		}
	}()
	result, err := scanner.Scan(server.options.Scanner)
	if err != nil {
		return err
	}
	mounts := make([]router.Mount, 0, len(result.Apps))
	available := make([]app.App, 0, len(result.Apps))
	for _, application := range result.Apps {
		var applicationHandler http.Handler
		var handlerErr error
		switch application.Kind {
		case app.KindCommand:
			if server.options.AsyncCommandStart {
				applicationHandler, handlerErr = server.supervisor.HandlerAsync(application)
			} else {
				applicationHandler, handlerErr = server.supervisor.Handler(application)
			}
			if commandState, found := server.supervisor.Snapshot(application.Slug); found {
				application.Status = commandState.Status
				application.Port = commandState.Port
				application.PrefersOwnPort = commandState.PrefersOwnPort
			}
		case app.KindPHP:
			if server.options.PHPHandler == nil {
				application.Status = "needs-runtime"
				applicationHandler = needsPHPRuntimeHandler()
			} else {
				applicationHandler, handlerErr = server.options.PHPHandler(application)
				if handlerErr == nil && applicationHandler == nil {
					application.Status = "needs-runtime"
					applicationHandler = needsPHPRuntimeHandler()
				}
			}
		default:
			applicationHandler = staticserver.New(application)
		}
		if handlerErr != nil {
			result.Warnings = append(result.Warnings, scanner.NewDiagnosticWarning("site_handler_unavailable", application.Path, i18n.Errorf("inspection.errorCannotServeSite", application.Slug, handlerErr)))
			continue
		}
		available = append(available, application)
		mounts = append(mounts, router.Mount{
			App:     application,
			Handler: applicationHandler,
		})
	}
	result.Apps = available
	if err := server.supervisor.Reconcile(result.Apps); err != nil {
		return err
	}
	entries := indexer.Build(result.Apps)
	databasePaths := make(map[string]map[string]string)
	for _, application := range result.Apps {
		if len(application.Databases) == 0 {
			continue
		}
		files := make(map[string]string, len(application.Databases))
		for _, relative := range application.Databases {
			files[relative] = filepath.Join(application.Path, filepath.FromSlash(relative))
		}
		databasePaths[application.Slug] = files
	}
	appWarnings := make(map[string][]i18n.Notice)
	for _, warning := range result.Warnings {
		for _, application := range result.Apps {
			relative, relativeErr := filepath.Rel(application.Path, warning.Path)
			if relativeErr == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && !filepath.IsAbs(relative) {
				appWarnings[application.Slug] = append(appWarnings[application.Slug], warning.Notice())
				break
			}
		}
	}
	publication := indexer.Snapshot{
		Entries: entries, Warnings: warningMessages(result.Warnings),
		AppWarnings: appWarnings, Databases: databasePaths,
	}
	if server.view != nil {
		if err := server.view.Publish(publication, server.dashboardOptions()); err != nil {
			return err
		}
	}
	server.router.Swap(mounts)
	peerMounts := make(map[string]router.Mount, len(mounts))
	for _, mount := range mounts {
		peerMounts[mount.App.Slug] = mount
	}
	server.retirePeerGrants(peerMounts)
	server.snapshot.Store(&snapshot{scan: result, mounts: peerMounts})
	server.rebuilds.Add(1)
	if server.options.Publish != nil {
		server.options.Publish(publication)
	}
	server.events.publish()
	return nil
}

func (server *Server) dashboardOptions() dashboard.Options {
	return dashboard.Options{
		Title:                server.options.DashboardTitle,
		Theme:                server.options.DashboardTheme,
		Warnings:             server.options.Warnings,
		Discovery:            server.options.Discovery,
		Funnel:               server.options.Funnel,
		SetTailscaleServe:    server.options.SetTailscaleServe,
		LocalHTTPSStatus:     server.options.LocalHTTPSStatus,
		SetLocalHTTPS:        server.options.SetLocalHTTPS,
		SetLocalTrust:        server.options.SetLocalTrust,
		RootCertificate:      server.options.RootCertificate,
		DismissNetworkChange: server.options.DismissNetworkChange,
		Addons:               server.options.Addons,
		ChangeAddon:          server.options.ChangeAddon,
		RestartApp: func(ctx context.Context, slug string) error {
			if server.options.RestartApp != nil {
				return server.options.RestartApp(ctx, slug)
			}
			return server.supervisor.Restart(slug)
		},
		OpenFolder: server.options.OpenFolder,
		Rescan:     server.Reconcile,
		Update:     server.options.Update,
	}
}

func (server *Server) serveCommandLogs(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		response.Header().Set("Allow", "GET, HEAD")
		writeControlError(response, request, "service.httpMethodNotAllowed", http.StatusMethodNotAllowed)
		return
	}
	slug := strings.TrimPrefix(request.URL.Path, "/_beacon/api/logs/")
	if slug == "" || strings.Contains(slug, "/") {
		http.NotFound(response, request)
		return
	}
	commandState, found := server.supervisor.Snapshot(slug)
	if !found {
		http.NotFound(response, request)
		return
	}
	if strings.Contains(request.Header.Get("Accept"), "text/event-stream") {
		server.streamCommandLogs(response, request, slug, commandState)
		return
	}
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(response).Encode(commandState); err != nil {
		writeControlError(response, request, "service.httpEncodeLogsFailed", http.StatusInternalServerError)
	}
}

func (server *Server) streamCommandLogs(response http.ResponseWriter, request *http.Request, slug string, initial supervisor.Snapshot) {
	flusher, ok := response.(http.Flusher)
	if !ok {
		writeControlError(response, request, "service.httpLiveLogsUnavailable", http.StatusInternalServerError)
		return
	}
	if err := http.NewResponseController(response).SetWriteDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
		writeControlError(response, request, "service.httpLogStreamPrepareFailed", http.StatusInternalServerError)
		return
	}
	if request.Method != http.MethodHead {
		select {
		case server.logClients <- struct{}{}:
			defer func() { <-server.logClients }()
		default:
			writeControlError(response, request, "service.httpLogStreamLimit", http.StatusServiceUnavailable)
			return
		}
	}
	response.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("X-Accel-Buffering", "no")
	writeSnapshot := func(snapshot supervisor.Snapshot) bool {
		var payload bytes.Buffer
		if err := json.NewEncoder(&payload).Encode(snapshot); err != nil {
			return false
		}
		_, err := fmt.Fprintf(response, "event: logs\ndata: %s\n", payload.Bytes())
		if err == nil {
			flusher.Flush()
		}
		return err == nil
	}
	if request.Method == http.MethodHead || !writeSnapshot(initial) {
		return
	}
	previous := initial
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-request.Context().Done():
			return
		case <-ticker.C:
			current, found := server.supervisor.Snapshot(slug)
			if !found {
				return
			}
			if current == previous {
				continue
			}
			if !writeSnapshot(current) {
				return
			}
			previous = current
		}
	}
}

func warningMessages(warnings []scanner.Warning) []i18n.Notice {
	messages := make([]i18n.Notice, 0, len(warnings))
	for _, warning := range warnings {
		messages = append(messages, warning.Notice())
	}
	return messages
}
