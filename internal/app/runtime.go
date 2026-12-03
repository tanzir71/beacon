package app

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/tanzir71/beacon/internal/app/drill"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/platform/statepaths"
	"github.com/tanzir71/beacon/internal/safety"
	"github.com/tanzir71/beacon/internal/shelf"
	"github.com/tanzir71/beacon/internal/sites/gateway"
	"github.com/tanzir71/beacon/internal/sites/indexer"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	beaconr "github.com/tanzir71/beacon/internal/sites/server"
	"github.com/tanzir71/beacon/internal/sites/snapshot"
	"github.com/tanzir71/beacon/internal/ui"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

// SitesResources are acquired inside a Sites invocation. Close must release any
// partially acquired resources even when the factory returns an error.
type SitesResources struct {
	Options beaconr.Options
	Close   func() error
}

// RuntimeOptions connects the four areas without giving one another's lifetime.
// Links and Events may be empty context-owned services during the U1 skeleton.
type RuntimeOptions struct {
	Sites                 func(context.Context) (SitesResources, error)
	UI                    ui.ServiceOptions
	Links                 Service
	Events                Service
	Bundles               *BundleOptions
	Drill                 *drill.Controller
	Backoff               Options
	PeerSites             gateway.Options
	SquareSites           SquareSiteOptions
	SiteProviders         func() []string
	KeepContact           func(context.Context, string) (bool, error)
	ManagedStateDirectory string
	Safety                *safety.Controller
}

type siteInvocation struct {
	ctx      context.Context
	backend  *beaconr.Server
	gateways *gateway.Manager
	copies   *snapshot.Distributor
	mu       sync.Mutex
	closing  bool
	requests sync.WaitGroup
	ready    atomic.Bool
}

type sitesService struct {
	factory   func(context.Context) (SitesResources, error)
	publish   func(indexer.Snapshot)
	runMu     sync.Mutex
	current   atomic.Pointer[siteInvocation]
	peerSites gateway.Options
	copies    snapshot.DistributionOptions
}

// Runtime owns the application supervisor and one stable shared HTTP handler.
// Network listeners belong to its caller, never an individual service.
type Runtime struct {
	supervisor            *Supervisor
	sites                 *sitesService
	ui                    *ui.Service
	http                  http.Handler
	mu                    sync.Mutex
	cancel                context.CancelFunc
	done                  chan struct{}
	runErr                error
	operator              string
	eventsReady           func() bool
	relay                 http.Handler
	bundles               *bundleJobs
	drill                 *drill.Controller
	saved                 *savedSites
	shelves               *shelf.Manager
	managedStateDirectory string
	safety                *safety.Controller
	squareSites           SquareSiteOptions
	siteProviders         func() []string
}

// NewRuntime creates the application without scanning, binding or starting work.
func NewRuntime(options RuntimeOptions) (*Runtime, error) {
	if options.Sites == nil {
		return nil, i18n.Errorf("service.errorTheSitesResourceFactoryIsRequired")
	}
	runtime := &Runtime{drill: options.Drill, managedStateDirectory: options.ManagedStateDirectory, safety: options.Safety, squareSites: options.SquareSites, siteProviders: options.SiteProviders}
	var err error
	runtime.bundles, err = newBundleJobs(options.Bundles)
	if err != nil {
		return nil, err
	}
	if runtime.bundles != nil {
		runtime.saved = newSavedSites(options.Bundles, options.PeerSites.RoundTrip, options.KeepContact, runtime.bundles.checkDirectory)
		runtime.shelves = shelf.New(filepath.Join(options.Bundles.Directory, "shelf"), options.Bundles.Identity, runtime.bundles.checkDirectory)
	}
	var operator [32]byte
	if _, err := rand.Read(operator[:]); err != nil {
		return nil, err
	}
	runtime.operator = hex.EncodeToString(operator[:])
	previousUIOptions := options.UI.Dashboard
	options.UI.Dashboard = func() dashboard.Options {
		var current dashboard.Options
		if previousUIOptions != nil {
			current = previousUIOptions()
		}
		if current.Rescan == nil {
			current.Rescan = runtime.Reconcile
		}
		current.Bundles = dashboard.BundleActions{
			Export: func(ctx context.Context, messages, book bool, passphrase, destination string) (string, error) {
				job, err := runtime.ExportBundle(ctx, BundleExportRequest{Messages: messages, AddressBook: book, Passphrase: passphrase, Destination: destination})
				return job.ID, err
			},
			Import: func(ctx context.Context, path, passphrase string) (string, error) {
				job, err := runtime.ImportBundle(ctx, BundleImportRequest{ArchivePath: path, Passphrase: passphrase})
				return job.ID, err
			},
			Cancel: runtime.CancelBundle,
			Upload: func(ctx context.Context, size int64, passphrase string) (string, error) {
				job, err := runtime.UploadBundle(ctx, size, passphrase)
				return job.ID, err
			},
			Append: runtime.AppendBundleUpload,
			ShelfPack: func(ctx context.Context, source, checksums, version, destination string) (string, error) {
				job, err := runtime.PackShelf(ctx, ShelfPackRequest{source, checksums, version, destination})
				return job.ID, err
			},
			ShelfImport: func(ctx context.Context, path, signer string) (string, error) {
				job, err := runtime.ImportShelf(ctx, path, signer)
				return job.ID, err
			},
			ShelfClear: func(ctx context.Context) (string, error) { job, err := runtime.ClearShelf(ctx); return job.ID, err },
		}
		current.PeerSites = dashboard.PeerSiteActions{List: runtime.sharedPeerSites, Share: runtime.sharePeerSite, Stop: runtime.stopPeerSite, Catalog: runtime.remoteSiteCatalog, Open: runtime.openRemoteSite, Remote: runtime.remoteSites, Saved: runtime.saved.status, Keep: runtime.saved.keep, Cancel: runtime.saved.cancelJob, Forget: runtime.saved.forget, OpenCopy: runtime.openSavedSite, Discard: runtime.saved.discard}
		current.PeerSites.SquareList = runtime.sharedSquareSites
		current.PeerSites.SquareShare = runtime.shareSquareSite
		current.PeerSites.SquareStop = runtime.stopSquareSite
		current.PeerSites.CopyList = runtime.sharedCopies
		current.PeerSites.CopyShare = runtime.shareCopy
		current.PeerSites.CopyStop = runtime.stopCopy
		current.PeerSites.CopyCatalog = runtime.remoteCopies
		current.PeerSites.KeepFrom = runtime.keepCopyFrom
		current.PeerSites.OpenAvailable = runtime.openAvailableSite
		current.PeerSites.SquareCopyList = runtime.sharedSquareCopies
		current.PeerSites.SquareCopyShare = runtime.shareSquareCopy
		current.PeerSites.SquareCopyStop = runtime.stopSquareCopy
		current.Squares.OpenSite = runtime.openSquareSite
		current.Squares.KeepSite = runtime.keepSquareListing
		current.Squares.OpenAvailable = runtime.openAvailableSquare
		current.Safety = dashboard.SafetyActions{Snapshot: runtime.safety.Snapshot, Backup: runtime.safety.Backup, Wipe: runtime.safety.Request, Start: runtime.safety.Start}
		current.Drill = dashboard.DrillActions{
			Start: func(ctx context.Context, seconds int) (string, error) {
				job, err := runtime.drill.Begin(ctx, seconds)
				return job.ID, err
			},
			Stop: runtime.drill.Stop,
		}
		if current.RestartApp == nil {
			current.RestartApp = func(_ context.Context, slug string) error {
				active := runtime.sites.acquire()
				if active == nil {
					return i18n.Errorf("service.errorTheSitesServiceIsUnavailable")
				}
				defer active.requests.Done()
				return active.backend.Restart(slug)
			}
		}
		return current
	}
	runtime.ui = ui.NewService(options.UI)
	if runtime.saved != nil {
		runtime.saved.retire = runtime.retireSavedSite
		options.PeerSites.Copy = runtime.saved.proof
		options.PeerSites.HasCopy = runtime.saved.has
		options.PeerSites.ReadCopy = runtime.saved.read
	}
	factory := options.Sites
	runtime.sites = &sitesService{factory: func(ctx context.Context) (SitesResources, error) {
		resources, err := factory(ctx)
		if err == nil {
			err = statepaths.ValidateSources(runtime.managedStateDirectory, resources.Options.Scanner.Roots, resources.Options.Scanner.Registered)
		}
		return resources, err
	}, publish: runtime.ui.Publish, peerSites: options.PeerSites}
	if runtime.saved != nil {
		runtime.sites.copies = snapshot.DistributionOptions{Copy: runtime.saved.proofID, Chunk: runtime.saved.chunk, Has: runtime.saved.has}
	}
	wait := ServiceFunc(func(ctx context.Context) error { <-ctx.Done(); return nil })
	if options.Links == nil {
		options.Links = wait
	}
	if options.Events == nil {
		options.Events = wait
	}
	if events, ok := options.Events.(interface{ Ready() bool }); ok {
		runtime.eventsReady = events.Ready
	}
	if events, ok := options.Events.(interface{ RelayHandler() http.Handler }); ok {
		runtime.relay = events.RelayHandler()
	}
	supervisor, err := New(map[string]Service{
		"sites": runtime.sites, "ui": runtime.ui, "links": options.Links, "events": options.Events,
	}, options.Backoff)
	if err != nil {
		return nil, err
	}
	runtime.supervisor = supervisor
	runtime.http = http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/_beacon/api/status" && runtime.operatorAuthorized(request) {
			if runtime.saved != nil && runtime.saved.hasContent.Load() {
				response.Header().Set("X-Beacon-Peer-Sites", "1")
				response.Header().Set("Cache-Control", "no-store")
			}
			if active := runtime.sites.acquire(); active != nil {
				if active.gateways.Count() > 0 {
					response.Header().Set("X-Beacon-Peer-Sites", "1")
					response.Header().Set("Cache-Control", "no-store")
				}
				active.requests.Done()
			}
		}
		const maximumBody = 64 << 20
		if request.ContentLength > maximumBody {
			http.Error(response, i18n.Text(i18n.Select(request), "service.httpBodyLimit"), http.StatusRequestEntityTooLarge)
			return
		}
		request.Body = http.MaxBytesReader(response, request.Body, maximumBody)
		seedAPI := request.URL.Path == "/_beacon/api/network/seeds" || strings.HasPrefix(request.URL.Path, "/_beacon/api/network/seeds/")
		bundleAPI := request.URL.Path == "/_beacon/api/bundle" || strings.HasPrefix(request.URL.Path, "/_beacon/api/bundle/")
		drillAPI := request.URL.Path == "/_beacon/api/drill" || strings.HasPrefix(request.URL.Path, "/_beacon/api/drill/")
		lighthouseAPI := request.URL.Path == "/_beacon/api/network/lighthouse" || strings.HasPrefix(request.URL.Path, "/_beacon/api/network/lighthouse/")
		routerAPI := request.URL.Path == "/_beacon/api/network/router" || strings.HasPrefix(request.URL.Path, "/_beacon/api/network/router/")
		peerSitesAPI := request.URL.Path == "/_beacon/api/sites/peers" || strings.HasPrefix(request.URL.Path, "/_beacon/api/sites/peers/")
		safetyAPI := request.URL.Path == "/_beacon/api/safety" || strings.HasPrefix(request.URL.Path, "/_beacon/api/safety/")
		squareAPI := request.URL.Path == "/_beacon/api/squares" || strings.HasPrefix(request.URL.Path, "/_beacon/api/squares/")
		if seedAPI {
			response.Header().Set("Cache-Control", "no-store")
		}
		// Phone credentials never grant dashboard authority. Apply the local
		// operator boundary to every dashboard API mutation, including older
		// hosting controls and future paths, before any UI/backend dispatch.
		api := request.URL.Path == "/_beacon/api" || strings.HasPrefix(request.URL.Path, "/_beacon/api/")
		mutation := request.Method != http.MethodGet && request.Method != http.MethodHead
		switch {
		case api && mutation && !runtime.operatorAuthorized(request):
			response.Header().Set("Cache-Control", "no-store")
			http.Error(response, i18n.Text(i18n.Select(request), "service.httpOperatorActionsOnly"), http.StatusForbidden)
		case (bundleAPI || drillAPI || lighthouseAPI || routerAPI || peerSitesAPI || safetyAPI || squareAPI) && !runtime.operatorAuthorized(request):
			response.Header().Set("Cache-Control", "no-store")
			http.Error(response, i18n.Text(i18n.Select(request), "service.httpOperatorOnly"), http.StatusForbidden)
		case request.URL.Path == "/_beacon/api/bundle" || request.URL.Path == "/_beacon/api/bundle/shelf" || strings.HasPrefix(request.URL.Path, "/_beacon/api/bundle/jobs/"):
			runtime.serveBundleRead(response, request)
		case request.URL.Path == "/_beacon/api/drill":
			runtime.serveDrillRead(response, request)
		case (seedAPI || request.URL.Path == "/_beacon/api/contacts" || strings.HasPrefix(request.URL.Path, "/_beacon/api/contacts/")) && !runtime.operatorAuthorized(request):
			http.Error(response, i18n.Text(i18n.Select(request), "service.httpOperatorOnly"), http.StatusForbidden)
		case request.URL.Path == "/_beacon/relay":
			if runtime.relay == nil {
				http.Error(response, i18n.Text(i18n.Select(request), "service.httpRelayUnavailable"), http.StatusServiceUnavailable)
				return
			}
			runtime.relay.ServeHTTP(response, request)
		case request.Method == http.MethodPost && request.URL.Path == "/_beacon/api/network/paths" && !runtime.operatorAuthorized(request):
			http.Error(response, i18n.Text(i18n.Select(request), "paths.operatorOnly"), http.StatusForbidden)
		case (strings.HasPrefix(request.URL.Path, "/_beacon/api/messages") || strings.HasPrefix(request.URL.Path, "/_beacon/api/attachments") || request.URL.Path == "/_beacon/api/sites") && !runtime.operatorAuthorized(request):
			http.Error(response, i18n.Text(i18n.Select(request), "service.httpOperatorOnly"), http.StatusForbidden)
		case request.URL.Path == "/_beacon/api/services":
			if request.Method != http.MethodGet {
				response.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			response.Header().Set("Content-Type", "application/json")
			statuses := supervisor.Snapshot()
			for name, status := range statuses {
				if status.diagnostic != nil {
					status.LastError = i18n.ErrorText(i18n.Select(request), status.diagnostic)
					statuses[name] = status
				}
			}
			if err := json.NewEncoder(response).Encode(statuses); err != nil {
				return
			}
		case request.URL.Path == "/_beacon/health", request.URL.Path == "/_beacon/healthz":
			response.Header().Set("Content-Type", "text/plain; charset=utf-8")
			response.WriteHeader(http.StatusOK)
			_, _ = response.Write([]byte("ok"))
		case request.URL.Path == "/_beacon":
			http.Redirect(response, request, "/_beacon/", http.StatusMovedPermanently)
		case request.URL.Path == "/_beacon/api/events", strings.HasPrefix(request.URL.Path, "/_beacon/api/logs/"):
			runtime.sites.ServeHTTP(response, request)
		case request.URL.Path == "/", strings.HasPrefix(request.URL.Path, "/_beacon/"):
			runtime.ui.ServeHTTP(response, request)
		default:
			runtime.sites.ServeHTTP(response, request)
		}
	})
	return runtime, nil
}

func operatorLoopback(request *http.Request) bool {
	host, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil {
		return false
	}
	address, err := netip.ParseAddr(host)
	return err == nil && address.Unmap().IsLoopback()
}

func (runtime *Runtime) operatorAuthorized(request *http.Request) bool {
	return operatorLoopback(request) && subtle.ConstantTimeCompare([]byte(request.Header.Get("X-Beacon-Operator")), []byte(runtime.operator)) == 1
}

// OperatorToken is an OS-local capability for the launcher/CLI, never HTTP status.
func (runtime *Runtime) OperatorToken() string { return runtime.operator }

// Start begins the one app supervisor; readiness is reported separately.
func (runtime *Runtime) Start(ctx context.Context) error {
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if runtime.cancel != nil {
		return i18n.Errorf("service.errorTheApplicationIsAlreadyStarted")
	}
	ctx, runtime.cancel = context.WithCancel(ctx)
	runtime.bundles.start(ctx)
	runtime.saved.start(ctx)
	runtime.shelves.Start(ctx)
	runtime.drill.Start(ctx)
	runtime.done = make(chan struct{})
	cancel := runtime.cancel
	go func() {
		defer close(runtime.done)
		err := runtime.supervisor.Run(ctx)
		cancel()
		runtime.runErr = i18n.Join(err, runtime.saved.close(), runtime.bundles.close(), runtime.shelves.Close(), runtime.drill.Close())
	}()
	return nil
}

// Close cancels and joins the supervisor and all its independently owned work.
func (runtime *Runtime) Close() error {
	runtime.mu.Lock()
	cancel, done := runtime.cancel, runtime.done
	runtime.mu.Unlock()
	if cancel == nil {
		return nil
	}
	cancel()
	<-done
	return runtime.runErr
}

// Handler is the stable common HTTP entrypoint for all four areas.
func (runtime *Runtime) Handler() http.Handler { return runtime.http }

// Services exposes local lifecycle control and observed status to the app owner.
func (runtime *Runtime) Services() *Supervisor { return runtime.supervisor }

// Ready means the current interface has rendered, not that a remote peer is up.
func (runtime *Runtime) Ready() bool { return runtime.ui.Ready() }

// StartupReady is the initial publication barrier, not a network-reach claim.
func (runtime *Runtime) StartupReady() bool {
	if !runtime.shelves.Ready() {
		return false
	}
	if runtime.saved != nil && !runtime.saved.ready.Load() {
		return false
	}
	if runtime.eventsReady != nil && !runtime.eventsReady() && runtime.supervisor.Snapshot()["events"].Failures == 0 {
		return false
	}
	active := runtime.sites.current.Load()
	sitesReady := active != nil && active.ctx.Err() == nil && active.ready.Load()
	if !sitesReady && runtime.supervisor.Snapshot()["sites"].Failures == 0 {
		return false
	}
	return runtime.ui.CaughtUp()
}

// RefreshInterface picks up application settings without rescanning site files.
func (runtime *Runtime) RefreshInterface() { runtime.ui.Refresh() }

// Scan returns only the live Sites invocation's scan.
func (runtime *Runtime) Scan() scanner.Result {
	active := runtime.sites.acquire()
	if active == nil {
		return scanner.Result{}
	}
	defer active.requests.Done()
	return active.backend.Scan()
}

// Reconcile requests an update from the live Sites service.
func (runtime *Runtime) Reconcile() error {
	active := runtime.sites.acquire()
	if active == nil {
		return i18n.Errorf("service.errorTheSitesServiceIsUnavailable")
	}
	defer active.requests.Done()
	return active.backend.Reconcile()
}

// UpdateConfiguration applies site settings and independently refreshes UI options.
func (runtime *Runtime) UpdateConfiguration(options scanner.Options, title, theme, pin string, first, last int) error {
	if err := statepaths.ValidateSources(runtime.managedStateDirectory, options.Roots, options.Registered); err != nil {
		return err
	}
	if runtime.bundles != nil {
		return runtime.bundles.updateSources(options, func() error { return runtime.updateSiteConfiguration(options, title, theme, pin, first, last) })
	}
	return runtime.updateSiteConfiguration(options, title, theme, pin, first, last)
}

func (runtime *Runtime) updateSiteConfiguration(options scanner.Options, title, theme, pin string, first, last int) error {
	active := runtime.sites.acquire()
	if active == nil {
		return i18n.Errorf("service.errorTheSitesServiceIsUnavailable")
	}
	defer active.requests.Done()
	if err := active.backend.UpdateConfiguration(options, title, theme, pin, first, last); err != nil {
		return err
	}
	runtime.ui.Refresh()
	return nil
}

func (service *sitesService) Run(ctx context.Context) (runErr error) {
	if !service.runMu.TryLock() {
		return i18n.Errorf("service.errorTheSitesServiceIsAlreadyRunning")
	}
	defer service.runMu.Unlock()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if ctx.Err() != nil {
		return nil
	}
	resources, err := service.factory(ctx)
	if resources.Close != nil {
		defer func() { runErr = i18n.Join(runErr, resources.Close()) }()
	}
	if err != nil {
		return err
	}
	var publishMu sync.Mutex
	var pending *indexer.Snapshot
	started, stopped := false, false
	resources.Options.Publish = func(snapshot indexer.Snapshot) {
		publishMu.Lock()
		defer publishMu.Unlock()
		if stopped {
			return
		}
		if !started {
			owned := snapshot.Clone()
			pending = &owned
			return
		}
		service.publish(snapshot)
	}
	backend, err := beaconr.NewWithOptions(resources.Options)
	if err != nil {
		return err
	}
	gateways := gateway.New(ctx, service.peerSites)
	active := &siteInvocation{ctx: ctx, backend: backend, gateways: gateways, copies: snapshot.NewDistributor(ctx, service.copies)}
	defer func() {
		service.current.CompareAndSwap(active, nil)
		active.mu.Lock()
		active.closing = true
		cancel()
		active.mu.Unlock()
		publishMu.Lock()
		stopped = true
		service.publish(indexer.Snapshot{})
		publishMu.Unlock()
		active.copies.Close()
		runErr = i18n.Join(runErr, backend.Close())
		gateways.Close()
		active.requests.Wait()
	}()
	if ctx.Err() != nil {
		return nil
	}
	service.current.Store(active)
	publishMu.Lock()
	started = true
	if pending != nil {
		service.publish(*pending)
		pending = nil
	}
	publishMu.Unlock()
	active.ready.Store(true)
	select {
	case <-ctx.Done():
		return nil
	case failure, open := <-backend.ServiceErrors():
		if open && failure != nil {
			return failure
		}
		return i18n.Errorf("service.errorTheSitesBackgroundWorkerStoppedUnexpectedly")
	case failure := <-gateways.Errors():
		return failure
	}
}

func (service *sitesService) acquire() *siteInvocation {
	active := service.current.Load()
	if active == nil {
		return nil
	}
	active.mu.Lock()
	defer active.mu.Unlock()
	if active.closing || active.ctx.Err() != nil {
		return nil
	}
	active.requests.Add(1)
	return active
}

func (service *sitesService) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	active := service.acquire()
	if active == nil {
		http.Error(response, i18n.Text(i18n.Select(request), "service.httpSitesUnavailable"), http.StatusServiceUnavailable)
		return
	}
	defer active.requests.Done()
	ctx, cancel := context.WithCancel(request.Context())
	stop := context.AfterFunc(active.ctx, cancel)
	defer stop()
	defer cancel()
	active.backend.Handler().ServeHTTP(response, request.WithContext(ctx))
}
