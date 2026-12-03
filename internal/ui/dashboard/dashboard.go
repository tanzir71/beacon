// Package dashboard serves Beacon's embedded, build-free web interface.
package dashboard

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/discovery"
	"github.com/tanzir71/beacon/internal/platform/version"
	"github.com/tanzir71/beacon/internal/sites/indexer"
	"github.com/tanzir71/beacon/internal/sites/sqlitebrowser"
	"github.com/tanzir71/beacon/internal/ui/resources"
)

//go:embed assets/*
var assets embed.FS

//go:embed modules/*
var modules embed.FS

type handler struct {
	localizedIndex       map[string][]byte
	language             string
	stylesheet           []byte
	script               []byte
	localizedHelp        map[string][]byte
	apps                 []indexer.Entry
	appWarnings          map[string][]i18n.Notice
	started              time.Time
	csrfToken            string
	warnings             []i18n.Notice
	discovery            func() discovery.Snapshot
	funnel               *discovery.FunnelManager
	setTailscaleServe    func(context.Context, bool) error
	localHTTPSStatus     func() LocalHTTPSStatus
	setLocalHTTPS        func(context.Context, bool) error
	setLocalTrust        func(bool) error
	rootCertificate      func() ([]byte, error)
	dismissNetworkChange func() error
	browseDatabase       func(context.Context, string, string) (sqlitebrowser.Snapshot, error)
	addons               func() []AddonStatus
	changeAddon          func(context.Context, string, string) error
	restartApp           func(context.Context, string) error
	openFolder           func(context.Context, string) error
	rescan               func() error
	changeAppSettings    func(context.Context, string, AppSettingsChange) error
	update               func() UpdateNotice
	people               func(context.Context) (PeopleSnapshot, error)
	messages             func(context.Context, string) ([]Message, error)
	sendMessage          func(context.Context, string, string) (Message, error)
	sendAttachments      func(context.Context, string, string, []events.Attachment) (Message, error)
	attachments          AttachmentActions
	attachmentIO         chan struct{}
	registerSite         func(context.Context, string) error
	deliveryPaths        pathSnapshot
	changeDeliveryMode   func(context.Context, string) error
	changeCautious       func(context.Context, bool) error
	networkReach         reachSnapshot
	contacts             ContactActions
	seeds                SeedActions
	bundles              BundleActions
	drill                DrillActions
	lighthouse           LighthouseActions
	router               RouterActions
	peerSites            PeerSiteActions
	safety               SafetyActions
	squares              SquareActions
}

// LocalHTTPSStatus is the live opt-in local TLS and trust state.
type LocalHTTPSStatus struct {
	Enabled        bool   `json:"enabled"`
	Port           int    `json:"port,omitempty"`
	TrustInstalled bool   `json:"trust_installed"`
	RootAvailable  bool   `json:"root_available"`
	Warning        string `json:"warning,omitempty"`
	Diagnostic     error  `json:"-"` // Retained until the request's language boundary.
}

// AddonStatus is the dashboard-safe state of one optional runtime pack.
type AddonStatus struct {
	Name           string `json:"name"`
	Title          string `json:"title"`
	Version        string `json:"version"`
	Description    string `json:"description"`
	Available      bool   `json:"available"`
	Installed      bool   `json:"installed"`
	Running        bool   `json:"running"`
	Busy           bool   `json:"busy"`
	Progress       int    `json:"progress,omitempty"`
	Connection     string `json:"connection,omitempty"`
	Message        string `json:"message,omitempty"`
	DescriptionKey string `json:"-"`
	Diagnostic     error  `json:"-"`
}

// UpdateNotice is a metadata-only link to a newer release.
type UpdateNotice struct {
	Available bool   `json:"available"`
	Version   string `json:"version,omitempty"`
	URL       string `json:"url,omitempty"`
}

// AppSettingsChange carries only the dashboard preferences the user changed.
type AppSettingsChange struct {
	Pinned *bool `json:"pinned"`
	Hidden *bool `json:"hidden"`
}

// Options supplies runtime information displayed by the dashboard.
type Options struct {
	Language             string
	Title                string
	Theme                string
	Warnings             []i18n.Notice
	AppWarnings          map[string][]i18n.Notice
	Discovery            func() discovery.Snapshot
	Funnel               *discovery.FunnelManager
	SetTailscaleServe    func(context.Context, bool) error
	LocalHTTPSStatus     func() LocalHTTPSStatus
	SetLocalHTTPS        func(context.Context, bool) error
	SetLocalTrust        func(bool) error
	RootCertificate      func() ([]byte, error)
	DismissNetworkChange func() error
	BrowseDatabase       func(context.Context, string, string) (sqlitebrowser.Snapshot, error)
	Addons               func() []AddonStatus
	ChangeAddon          func(context.Context, string, string) error
	RestartApp           func(context.Context, string) error
	OpenFolder           func(context.Context, string) error
	Rescan               func() error
	ChangeAppSettings    func(context.Context, string, AppSettingsChange) error
	Update               func() UpdateNotice
	People               func(context.Context) (PeopleSnapshot, error)
	Messages             func(context.Context, string) ([]Message, error)
	SendMessage          func(context.Context, string, string) (Message, error)
	SendAttachments      func(context.Context, string, string, []events.Attachment) (Message, error)
	Attachments          AttachmentActions
	// RegisterSite validates and registers an existing folder by reference, without changing it.
	RegisterSite       func(context.Context, string) error
	DeliveryPaths      func(context.Context) (DeliveryPaths, error)
	ChangeDeliveryMode func(context.Context, string) error
	ChangeCautious     func(context.Context, bool) error
	NetworkReach       reachSnapshot
	Contacts           ContactActions
	Seeds              SeedActions
	Bundles            BundleActions
	Drill              DrillActions
	Lighthouse         LighthouseActions
	Router             RouterActions
	PeerSites          PeerSiteActions
	Safety             SafetyActions
	Squares            SquareActions
	// CSRFToken is supplied by the owning UI invocation, never by HTTP/config.
	// Nil/zero creates an independent random token for this standalone handler.
	CSRFToken *CSRFToken
}

// New returns the embedded dashboard handler.
func New(applications []indexer.Entry) (http.Handler, error) {
	return NewWithOptions(applications, Options{})
}

// NewWithOptions returns the embedded dashboard handler with runtime warnings.
func NewWithOptions(applications []indexer.Entry, options Options) (http.Handler, error) {
	stylesheet, _ := assets.ReadFile("assets/app.css")
	script, _ := assets.ReadFile("assets/app.js")
	token := options.CSRFToken
	if token == nil || token.value == "" {
		var err error
		token, err = NewCSRFToken()
		if err != nil {
			return nil, err
		}
	}
	title := strings.TrimSpace(options.Title)
	if title == "" {
		title = "Beacon"
	}
	theme := strings.ToLower(strings.TrimSpace(options.Theme))
	if theme != "light" && theme != "dark" {
		theme = "auto"
	}
	localizedIndex := make(map[string][]byte)
	localizedHelp := make(map[string][]byte)
	for _, locale := range []string{"en", "bn"} {
		page, err := RenderIndex(locale, title, theme)
		if err != nil {
			return nil, i18n.Errorf("service.errorRenderDashboard", locale, err)
		}
		localizedIndex[locale] = page
		help, err := renderPage("assets/dhcp.html", locale, title, theme)
		if err != nil {
			return nil, i18n.Errorf("service.errorRenderDashboardHelp", locale, err)
		}
		localizedHelp[locale] = help
	}
	return &handler{
		bundles:              options.Bundles,
		drill:                options.Drill,
		lighthouse:           options.Lighthouse,
		router:               options.Router,
		peerSites:            options.PeerSites,
		safety:               options.Safety,
		squares:              options.Squares,
		localizedIndex:       localizedIndex,
		language:             i18n.Normalize(options.Language),
		stylesheet:           stylesheet,
		script:               script,
		localizedHelp:        localizedHelp,
		apps:                 indexer.CloneEntries(applications),
		appWarnings:          cloneAppWarnings(options.AppWarnings),
		started:              time.Now(),
		csrfToken:            token.value,
		warnings:             i18n.CloneNotices(options.Warnings),
		discovery:            options.Discovery,
		funnel:               options.Funnel,
		setTailscaleServe:    options.SetTailscaleServe,
		localHTTPSStatus:     options.LocalHTTPSStatus,
		setLocalHTTPS:        options.SetLocalHTTPS,
		setLocalTrust:        options.SetLocalTrust,
		rootCertificate:      options.RootCertificate,
		dismissNetworkChange: options.DismissNetworkChange,
		browseDatabase:       options.BrowseDatabase,
		addons:               options.Addons,
		changeAddon:          options.ChangeAddon,
		restartApp:           options.RestartApp,
		openFolder:           options.OpenFolder,
		rescan:               options.Rescan,
		changeAppSettings:    options.ChangeAppSettings,
		update:               options.Update,
		people:               options.People,
		messages:             options.Messages,
		sendMessage:          options.SendMessage,
		sendAttachments:      options.SendAttachments,
		attachments:          options.Attachments,
		attachmentIO:         make(chan struct{}, 1),
		registerSite:         options.RegisterSite,
		deliveryPaths:        options.DeliveryPaths,
		changeDeliveryMode:   options.ChangeDeliveryMode,
		changeCautious:       options.ChangeCautious,
		networkReach:         options.NetworkReach,
		contacts:             options.Contacts,
		seeds:                options.Seeds,
	}, nil
}

func cloneAppWarnings(source map[string][]i18n.Notice) map[string][]i18n.Notice {
	cloned := make(map[string][]i18n.Notice, len(source))
	for slug, warnings := range source {
		cloned[slug] = i18n.CloneNotices(warnings)
	}
	return cloned
}

func (dashboard *handler) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	if request.URL.Path == "/_beacon/api/network/router" || strings.HasPrefix(request.URL.Path, "/_beacon/api/network/router/") {
		dashboard.serveRouter(response, request)
		return
	}
	if request.URL.Path == "/_beacon/api/network/lighthouse" || strings.HasPrefix(request.URL.Path, "/_beacon/api/network/lighthouse/") {
		dashboard.serveLighthouse(response, request)
		return
	}
	if request.URL.Path == "/_beacon/api/sites/peers" || strings.HasPrefix(request.URL.Path, "/_beacon/api/sites/peers/") {
		dashboard.servePeerSites(response, request)
		return
	}
	if request.URL.Path == "/_beacon/api/safety" || strings.HasPrefix(request.URL.Path, "/_beacon/api/safety/") {
		dashboard.serveSafety(response, request)
		return
	}
	if request.URL.Path == "/_beacon/api/squares" || strings.HasPrefix(request.URL.Path, "/_beacon/api/squares/") {
		dashboard.serveSquares(response, request)
		return
	}
	if strings.HasPrefix(request.URL.Path, "/_beacon/api/drill/") {
		dashboard.serveDrillMutation(response, request)
		return
	}
	if strings.HasPrefix(request.URL.Path, "/_beacon/api/bundle/") {
		dashboard.serveBundleMutation(response, request)
		return
	}
	if request.URL.Path == "/_beacon/api/network/seeds" || strings.HasPrefix(request.URL.Path, "/_beacon/api/network/seeds/") {
		dashboard.serveSeeds(response, request)
		return
	}
	if request.URL.Path == "/_beacon/api/network/reach" {
		dashboard.serveReach(response, request)
		return
	}

	if request.URL.Path == "/_beacon/api/network/paths" {
		dashboard.serveDeliveryPaths(response, request)
		return
	}
	if request.URL.Path == "/_beacon/api/contacts" || strings.HasPrefix(request.URL.Path, "/_beacon/api/contacts/") {
		dashboard.serveContacts(response, request)
		return
	}

	if request.URL.Path == "/_beacon/api/sites" {
		dashboard.serveRegisterSite(response, request)
		return
	}
	if request.URL.Path == "/_beacon/api/people" || request.URL.Path == "/_beacon/api/messages" {
		dashboard.serveDomain(response, request)
		return
	}
	if request.URL.Path == "/_beacon/api/attachments" || strings.HasPrefix(request.URL.Path, "/_beacon/api/attachments/") {
		dashboard.serveAttachments(response, request)
		return
	}
	if request.Method == http.MethodPost && strings.HasPrefix(request.URL.Path, "/_beacon/api/apps/") && strings.HasSuffix(request.URL.Path, "/settings") {
		dashboard.serveAppSettings(response, request)
		return
	}
	if request.Method == http.MethodPost && request.URL.Path == "/_beacon/api/open-folder" {
		dashboard.serveOpenFolder(response, request)
		return
	}
	if request.Method == http.MethodPost && request.URL.Path == "/_beacon/api/rescan" {
		dashboard.serveRescan(response, request)
		return
	}
	if request.Method == http.MethodPost && strings.HasPrefix(request.URL.Path, "/_beacon/api/apps/") && strings.HasSuffix(request.URL.Path, "/restart") {
		dashboard.serveAppRestart(response, request)
		return
	}
	if request.Method == http.MethodPost && strings.HasPrefix(request.URL.Path, "/_beacon/api/addons/") {
		dashboard.serveAddonChange(response, request)
		return
	}
	if request.Method == http.MethodPost && strings.HasPrefix(request.URL.Path, "/_beacon/api/sharing/funnel/") {
		dashboard.serveFunnelChange(response, request)
		return
	}
	if request.Method == http.MethodPost && request.URL.Path == "/_beacon/api/sharing/tailscale" {
		dashboard.serveTailscaleServeChange(response, request)
		return
	}
	if request.Method == http.MethodPost && request.URL.Path == "/_beacon/api/https" {
		dashboard.serveLocalHTTPSChange(response, request)
		return
	}
	if request.Method == http.MethodPost && request.URL.Path == "/_beacon/api/trust" {
		dashboard.serveLocalTrustChange(response, request)
		return
	}
	if request.Method == http.MethodPost && request.URL.Path == "/_beacon/api/network-change/dismiss" {
		dashboard.serveNetworkChangeDismiss(response, request)
		return
	}
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		response.Header().Set("Allow", "GET, HEAD")
		http.Error(response, localizedMessage(request, "uiMethodNotAllowed"), http.StatusMethodNotAllowed)
		return
	}

	var content []byte
	switch request.URL.Path {
	case "/", "/_beacon/":
		response.Header().Set("Content-Type", "text/html; charset=utf-8")
		response.Header().Set("Cache-Control", "no-store")
		locale := i18n.Select(request)
		if i18n.Normalize(request.URL.Query().Get("lang")) == "" && dashboard.language != "" {
			locale = dashboard.language
		}
		response.Header().Set("Content-Language", i18n.Language(locale))
		response.Header().Set("Vary", "Accept-Language")
		content = dashboard.localizedIndex[locale]
	case "/_beacon/app.css":
		response.Header().Set("Content-Type", "text/css; charset=utf-8")
		response.Header().Set("Cache-Control", "public, max-age=300")
		content = dashboard.stylesheet
	case "/_beacon/app.js":
		response.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		response.Header().Set("Cache-Control", "public, max-age=300")
		content = dashboard.script
	case "/_beacon/squares.js":
		content, _ = modules.ReadFile("modules/squares.js")
		response.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		response.Header().Set("Cache-Control", "public, max-age=300")
	case "/_beacon/squares.css":
		content, _ = modules.ReadFile("modules/squares.css")
		response.Header().Set("Content-Type", "text/css; charset=utf-8")
		response.Header().Set("Cache-Control", "public, max-age=300")
	case "/_beacon/i18n/squares/en.json", "/_beacon/i18n/squares/bn.json":
		locale := "en"
		if request.URL.Path == "/_beacon/i18n/squares/bn.json" {
			locale = "bn"
		}
		content = i18n.JSONFor(locale, "squares")
		response.Header().Set("Content-Type", "application/json; charset=utf-8")
		response.Header().Set("Cache-Control", "public, max-age=300")
	case "/_beacon/chat.js", "/_beacon/sites.js", "/_beacon/network.js", "/_beacon/contacts.js", "/_beacon/seeds.js", "/_beacon/bundles.js", "/_beacon/drills.js", "/_beacon/lighthouse.js", "/_beacon/peer-sites.js", "/_beacon/safety.js":
		name := "modules/chat.js"
		if request.URL.Path == "/_beacon/safety.js" {
			name = "modules/safety.js"
		}
		if request.URL.Path == "/_beacon/peer-sites.js" {
			name = "modules/peer-sites.js"
		}
		if request.URL.Path == "/_beacon/sites.js" {
			name = "modules/sites.js"
		}
		if request.URL.Path == "/_beacon/network.js" {
			name = "modules/network.js"
		}
		if request.URL.Path == "/_beacon/contacts.js" {
			name = "modules/contacts.js"
		}
		if request.URL.Path == "/_beacon/seeds.js" {
			name = "modules/seeds.js"
		}
		if request.URL.Path == "/_beacon/bundles.js" {
			name = "modules/bundles.js"
		}
		if request.URL.Path == "/_beacon/drills.js" {
			name = "modules/drills.js"
		}
		if request.URL.Path == "/_beacon/lighthouse.js" {
			name = "modules/lighthouse.js"
		}
		content, _ = modules.ReadFile(name)
		response.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		response.Header().Set("Cache-Control", "public, max-age=300")
	case "/_beacon/contacts.css", "/_beacon/seeds.css", "/_beacon/bundles.css", "/_beacon/drills.css", "/_beacon/lighthouse.css", "/_beacon/safety.css":
		name := "modules/contacts.css"
		if request.URL.Path == "/_beacon/safety.css" {
			name = "modules/safety.css"
		}
		if request.URL.Path == "/_beacon/seeds.css" {
			name = "modules/seeds.css"
		}
		if request.URL.Path == "/_beacon/bundles.css" {
			name = "modules/bundles.css"
		}
		if request.URL.Path == "/_beacon/drills.css" {
			name = "modules/drills.css"
		}
		if request.URL.Path == "/_beacon/lighthouse.css" {
			name = "modules/lighthouse.css"
		}
		content, _ = modules.ReadFile(name)
		response.Header().Set("Content-Type", "text/css; charset=utf-8")
		response.Header().Set("Cache-Control", "public, max-age=300")
	case "/_beacon/i18n/safety/en.json", "/_beacon/i18n/safety/bn.json":
		locale := "en"
		if request.URL.Path == "/_beacon/i18n/safety/bn.json" {
			locale = "bn"
		}
		content = i18n.JSONFor(locale, "safety")
		response.Header().Set("Content-Type", "application/json; charset=utf-8")
		response.Header().Set("Cache-Control", "public, max-age=300")
	case "/_beacon/i18n/sites/en.json", "/_beacon/i18n/sites/bn.json":
		locale := "en"
		if request.URL.Path == "/_beacon/i18n/sites/bn.json" {
			locale = "bn"
		}
		content = i18n.JSONFor(locale, "sites")
		response.Header().Set("Content-Type", "application/json; charset=utf-8")
		response.Header().Set("Content-Language", i18n.Language(locale))
		response.Header().Set("Cache-Control", "public, max-age=300")
	case "/_beacon/i18n/lighthouse/en.json", "/_beacon/i18n/lighthouse/bn.json":
		locale := "en"
		if request.URL.Path == "/_beacon/i18n/lighthouse/bn.json" {
			locale = "bn"
		}
		content = i18n.JSONFor(locale, "lighthouse")
		response.Header().Set("Content-Type", "application/json; charset=utf-8")
		response.Header().Set("Content-Language", i18n.Language(locale))
		response.Header().Set("Cache-Control", "public, max-age=300")
	case "/_beacon/i18n/contacts/en.json", "/_beacon/i18n/contacts/bn.json":
		locale := "en"
		if request.URL.Path == "/_beacon/i18n/contacts/bn.json" {
			locale = "bn"
		}
		content = i18n.JSONFor(locale, "contacts")
		response.Header().Set("Content-Type", "application/json; charset=utf-8")
		response.Header().Set("Content-Language", i18n.Language(locale))
		response.Header().Set("Cache-Control", "public, max-age=300")
	case "/_beacon/i18n/delivery/en.json", "/_beacon/i18n/delivery/bn.json":
		locale := "en"
		if request.URL.Path == "/_beacon/i18n/delivery/bn.json" {
			locale = "bn"
		}
		content = i18n.JSONFor(locale, "delivery")
		response.Header().Set("Content-Type", "application/json; charset=utf-8")
		response.Header().Set("Content-Language", i18n.Language(locale))
		response.Header().Set("Cache-Control", "public, max-age=300")
	case "/_beacon/i18n/drills/en.json", "/_beacon/i18n/drills/bn.json":
		locale := "en"
		if request.URL.Path == "/_beacon/i18n/drills/bn.json" {
			locale = "bn"
		}
		content = i18n.JSONFor(locale, "drills")
		response.Header().Set("Content-Type", "application/json; charset=utf-8")
		response.Header().Set("Content-Language", i18n.Language(locale))
		response.Header().Set("Cache-Control", "public, max-age=300")
	case "/_beacon/i18n/bundles/en.json", "/_beacon/i18n/bundles/bn.json":
		locale := "en"
		if request.URL.Path == "/_beacon/i18n/bundles/bn.json" {
			locale = "bn"
		}
		content = i18n.JSONFor(locale, "bundles")
		response.Header().Set("Content-Type", "application/json; charset=utf-8")
		response.Header().Set("Content-Language", i18n.Language(locale))
		response.Header().Set("Cache-Control", "public, max-age=300")
	case "/_beacon/i18n/seeds/en.json", "/_beacon/i18n/seeds/bn.json":
		locale := "en"
		if request.URL.Path == "/_beacon/i18n/seeds/bn.json" {
			locale = "bn"
		}
		content = i18n.JSONFor(locale, "seeds")
		response.Header().Set("Content-Type", "application/json; charset=utf-8")
		response.Header().Set("Content-Language", i18n.Language(locale))
		response.Header().Set("Cache-Control", "public, max-age=300")
	case "/_beacon/i18n/paths/en.json", "/_beacon/i18n/paths/bn.json":
		locale := "en"
		if request.URL.Path == "/_beacon/i18n/paths/bn.json" {
			locale = "bn"
		}
		content = i18n.JSONFor(locale, "paths")
		response.Header().Set("Content-Type", "application/json; charset=utf-8")
		response.Header().Set("Content-Language", i18n.Language(locale))
		response.Header().Set("Cache-Control", "public, max-age=300")
	case "/_beacon/i18n/en.json", "/_beacon/i18n/bn.json":
		locale := "en"
		if request.URL.Path == "/_beacon/i18n/bn.json" {
			locale = "bn"
		}
		content = i18n.JSONFor(locale, "")
		response.Header().Set("Content-Type", "application/json; charset=utf-8")
		response.Header().Set("Content-Language", i18n.Language(locale))
		response.Header().Set("Cache-Control", "public, max-age=300")
	case "/_beacon/jetbrains-mono.woff2":
		content, _ = resources.Read("fonts/jetbrains-mono.woff2")
		response.Header().Set("Content-Type", "font/woff2")
		response.Header().Set("Cache-Control", "public, max-age=3600")
	case "/_beacon/OFL-JetBrains-Mono.txt":
		content, _ = resources.Read("fonts/OFL-JetBrains-Mono.txt")
		response.Header().Set("Content-Type", "text/plain; charset=utf-8")
		response.Header().Set("Cache-Control", "public, max-age=3600")
	case "/_beacon/anek-latin.woff2":
		content, _ = resources.Read("fonts/anek-latin.woff2")
		response.Header().Set("Content-Type", "font/woff2")
		response.Header().Set("Cache-Control", "public, max-age=3600")
	case "/_beacon/OFL-Anek-Latin.txt":
		content, _ = resources.Read("fonts/OFL-Anek-Latin.txt")
		response.Header().Set("Content-Type", "text/plain; charset=utf-8")
		response.Header().Set("Cache-Control", "public, max-age=3600")
	case "/_beacon/beam.svg":
		content, _ = resources.Read("beam.svg")
		response.Header().Set("Content-Type", "image/svg+xml")
		response.Header().Set("Cache-Control", "public, max-age=3600")
	case "/_beacon/help/dhcp-reservation":
		response.Header().Set("Content-Type", "text/html; charset=utf-8")
		response.Header().Set("Cache-Control", "public, max-age=3600")
		locale := i18n.Select(request)
		response.Header().Set("Content-Language", i18n.Language(locale))
		response.Header().Set("Vary", "Accept-Language")
		content = dashboard.localizedHelp[locale]
	case "/_beacon/api/apps":
		dashboard.serveJSON(response, request, localizedEntries(request, dashboard.visibleApps(request.URL.Query().Get("include_hidden") == "1")))
		return
	case "/_beacon/api/search":
		dashboard.serveJSON(response, request, localizedEntries(request, indexer.Search(dashboard.visibleApps(false), request.URL.Query().Get("q"))))
		return
	case "/_beacon/api/urls":
		dashboard.serveAdvertisedURLs(response, request)
		return
	case "/_beacon/api/qr":
		dashboard.serveQR(response, request)
		return
	case "/_beacon/api/status":
		dashboard.serveStatus(response, request)
		return
	case "/_beacon/api/addons":
		if dashboard.addons == nil {
			dashboard.serveJSON(response, request, []AddonStatus{})
		} else {
			values := append([]AddonStatus{}, dashboard.addons()...)
			for index := range values {
				if values[index].DescriptionKey != "" {
					values[index].Description = i18n.Text(i18n.Select(request), values[index].DescriptionKey)
				}
				if values[index].Diagnostic != nil {
					values[index].Message = localizedDiagnostic(request, values[index].Diagnostic)
				}
			}
			dashboard.serveJSON(response, request, values)
		}
		return
	case "/_beacon/api/https/root.pem":
		dashboard.serveRootCertificate(response, request)
		return
	case "/_beacon/healthz":
		dashboard.serveHealth(response, request)
		return
	default:
		if strings.HasPrefix(request.URL.Path, "/_beacon/api/databases/") {
			dashboard.serveDatabase(response, request)
			return
		}
		if strings.HasPrefix(request.URL.Path, "/_beacon/api/apps/") {
			dashboard.serveAppDetail(response, request)
			return
		}
		http.NotFound(response, request)
		return
	}
	response.Header().Set("X-Content-Type-Options", "nosniff")
	response.Header().Set(
		"Content-Security-Policy",
		"default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; connect-src 'self'",
	)
	response.Header().Set("Content-Length", strconv.Itoa(len(content)))
	response.WriteHeader(http.StatusOK)
	if request.Method == http.MethodHead {
		return
	}
	_, _ = response.Write(content)
}

func (dashboard *handler) authorizeMutation(response http.ResponseWriter, request *http.Request) bool {
	if request.Header.Get("X-Beacon-CSRF") != dashboard.csrfToken {
		http.Error(response, localizedMessage(request, "uiRefreshTheDashboardAndTryAgain"), http.StatusForbidden)
		return false
	}
	origin, err := url.Parse(request.Header.Get("Origin"))
	scheme := "http"
	if request.TLS != nil {
		scheme = "https"
	}
	if err != nil || origin.Scheme != scheme || !strings.EqualFold(origin.Host, request.Host) {
		http.Error(response, localizedMessage(request, "uiThisChangeMustComeFromTheOpen"), http.StatusForbidden)
		return false
	}
	return true
}

func (dashboard *handler) serveOpenFolder(response http.ResponseWriter, request *http.Request) {
	if !dashboard.authorizeMutation(response, request) {
		return
	}
	request.Body = http.MaxBytesReader(response, request.Body, 4<<10)
	var payload struct {
		Slug string `json:"slug"`
	}
	if err := json.NewDecoder(request.Body).Decode(&payload); err != nil && !errors.Is(err, io.EOF) {
		http.Error(response, localizedMessage(request, "uiChooseAnAppFolderToOpen"), http.StatusBadRequest)
		return
	}
	if payload.Slug != "" && (strings.Contains(payload.Slug, "/") || !dashboard.hasApp(payload.Slug)) {
		http.NotFound(response, request)
		return
	}
	if dashboard.openFolder == nil {
		http.Error(response, localizedMessage(request, "uiOpeningTheAppsFolderIsNotAvailable"), http.StatusServiceUnavailable)
		return
	}
	if err := dashboard.openFolder(request.Context(), payload.Slug); err != nil {
		http.Error(response, localizedMessage(request, "uiBeaconCouldNotOpenThisFolderDetail")+localizedDiagnostic(request, err), http.StatusInternalServerError)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

func (dashboard *handler) serveRescan(response http.ResponseWriter, request *http.Request) {
	if !dashboard.authorizeMutation(response, request) {
		return
	}
	if dashboard.rescan == nil {
		http.Error(response, localizedMessage(request, "uiRescanIsNotAvailable"), http.StatusServiceUnavailable)
		return
	}
	if err := dashboard.rescan(); err != nil {
		http.Error(response, localizedMessage(request, "uiBeaconCouldNotRescanYourAppsDetail")+localizedDiagnostic(request, err), http.StatusInternalServerError)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

func (dashboard *handler) serveAppSettings(response http.ResponseWriter, request *http.Request) {
	if !dashboard.authorizeMutation(response, request) {
		return
	}
	slug := strings.TrimSuffix(strings.TrimPrefix(request.URL.Path, "/_beacon/api/apps/"), "/settings")
	if slug == "" || strings.Contains(slug, "/") || !dashboard.hasApp(slug) {
		http.NotFound(response, request)
		return
	}
	request.Body = http.MaxBytesReader(response, request.Body, 4<<10)
	var change AppSettingsChange
	if err := json.NewDecoder(request.Body).Decode(&change); err != nil || (change.Pinned == nil && change.Hidden == nil) {
		http.Error(response, localizedMessage(request, "uiChooseWhetherThisAppIsPinnedOr"), http.StatusBadRequest)
		return
	}
	if dashboard.changeAppSettings == nil {
		http.Error(response, localizedMessage(request, "uiAppDisplaySettingsAreNotAvailable"), http.StatusServiceUnavailable)
		return
	}
	if err := dashboard.changeAppSettings(request.Context(), slug, change); err != nil {
		http.Error(response, localizedMessage(request, "uiBeaconCouldNotSaveThisAppSettingDetail")+localizedDiagnostic(request, err), http.StatusInternalServerError)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

func (dashboard *handler) serveAppRestart(response http.ResponseWriter, request *http.Request) {
	if !dashboard.authorizeMutation(response, request) {
		return
	}
	slug := strings.TrimSuffix(strings.TrimPrefix(request.URL.Path, "/_beacon/api/apps/"), "/restart")
	if slug == "" || strings.Contains(slug, "/") || !dashboard.hasApp(slug) {
		http.NotFound(response, request)
		return
	}
	if dashboard.restartApp == nil {
		http.Error(response, localizedMessage(request, "uiRestartIsNotAvailableForThisApp"), http.StatusServiceUnavailable)
		return
	}
	if err := dashboard.restartApp(request.Context(), slug); err != nil {
		http.Error(response, localizedMessage(request, "uiBeaconCouldNotRestartThisAppDetail")+localizedDiagnostic(request, err), http.StatusBadGateway)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

func (dashboard *handler) visibleApps(includeHidden bool) []indexer.Entry {
	if includeHidden {
		return append([]indexer.Entry{}, dashboard.apps...)
	}
	visible := make([]indexer.Entry, 0, len(dashboard.apps))
	for _, application := range dashboard.apps {
		if !application.Hidden {
			visible = append(visible, application)
		}
	}
	return visible
}

func (dashboard *handler) serveAddonChange(response http.ResponseWriter, request *http.Request) {
	if !dashboard.authorizeMutation(response, request) {
		return
	}
	name := strings.TrimPrefix(request.URL.Path, "/_beacon/api/addons/")
	if name == "" || strings.Contains(name, "/") {
		http.NotFound(response, request)
		return
	}
	request.Body = http.MaxBytesReader(response, request.Body, 4<<10)
	var payload struct {
		Action string `json:"action"`
	}
	if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
		http.Error(response, localizedMessage(request, "uiChooseAnAddOnAction"), http.StatusBadRequest)
		return
	}
	switch payload.Action {
	case "install", "remove", "start", "stop":
	default:
		http.Error(response, localizedMessage(request, "uiChooseInstallRemoveStartOrStop"), http.StatusBadRequest)
		return
	}
	if dashboard.changeAddon == nil {
		http.Error(response, localizedMessage(request, "uiAddOnChangesAreNotAvailable"), http.StatusServiceUnavailable)
		return
	}
	if err := dashboard.changeAddon(request.Context(), name, payload.Action); err != nil {
		http.Error(response, localizedMessage(request, "uiBeaconCouldNotChangeThisAddOnDetail")+localizedDiagnostic(request, err), http.StatusBadGateway)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

func (dashboard *handler) serveDatabase(response http.ResponseWriter, request *http.Request) {
	slug := strings.TrimPrefix(request.URL.Path, "/_beacon/api/databases/")
	if slug == "" || strings.Contains(slug, "/") {
		http.NotFound(response, request)
		return
	}
	file := request.URL.Query().Get("file")
	allowed := false
	for _, entry := range dashboard.apps {
		if entry.Slug != slug {
			continue
		}
		for _, candidate := range entry.Databases {
			if candidate == file {
				allowed = true
				break
			}
		}
		break
	}
	if !allowed {
		http.NotFound(response, request)
		return
	}
	if dashboard.browseDatabase == nil {
		http.Error(response, localizedMessage(request, "uiDatabaseBrowsingIsNotAvailable"), http.StatusServiceUnavailable)
		return
	}
	snapshot, err := dashboard.browseDatabase(request.Context(), slug, file)
	if err != nil {
		http.Error(response, localizedMessage(request, "uiBeaconCouldNotReadThisDatabaseDetail")+localizedDiagnostic(request, err), http.StatusUnprocessableEntity)
		return
	}
	snapshot.Path = file
	dashboard.serveJSON(response, request, snapshot)
}

func (dashboard *handler) serveLocalHTTPSChange(response http.ResponseWriter, request *http.Request) {
	if !dashboard.authorizeMutation(response, request) {
		return
	}
	request.Body = http.MaxBytesReader(response, request.Body, 4<<10)
	var payload struct {
		Enabled *bool `json:"enabled"`
	}
	if err := json.NewDecoder(request.Body).Decode(&payload); err != nil || payload.Enabled == nil {
		http.Error(response, localizedMessage(request, "uiChooseWhetherLocalHTTPSShouldBeOn"), http.StatusBadRequest)
		return
	}
	if dashboard.setLocalHTTPS == nil {
		http.Error(response, localizedMessage(request, "uiLocalHTTPSIsNotAvailable"), http.StatusServiceUnavailable)
		return
	}
	if err := dashboard.setLocalHTTPS(request.Context(), *payload.Enabled); err != nil {
		http.Error(response, localizedMessage(request, "uiBeaconCouldNotChangeLocalHTTPSDetail")+localizedDiagnostic(request, err), http.StatusBadGateway)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

func (dashboard *handler) serveLocalTrustChange(response http.ResponseWriter, request *http.Request) {
	if !dashboard.authorizeMutation(response, request) {
		return
	}
	request.Body = http.MaxBytesReader(response, request.Body, 4<<10)
	var payload struct {
		Installed *bool `json:"installed"`
	}
	if err := json.NewDecoder(request.Body).Decode(&payload); err != nil || payload.Installed == nil {
		http.Error(response, localizedMessage(request, "uiChooseWhetherThisComputerShouldTrustThe"), http.StatusBadRequest)
		return
	}
	if dashboard.setLocalTrust == nil {
		http.Error(response, localizedMessage(request, "uiLocalCertificateTrustIsNotAvailable"), http.StatusServiceUnavailable)
		return
	}
	if err := dashboard.setLocalTrust(*payload.Installed); err != nil {
		http.Error(response, localizedMessage(request, "uiBeaconCouldNotChangeLocalCertificateTrustDetail")+localizedDiagnostic(request, err), http.StatusBadGateway)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

func (dashboard *handler) serveRootCertificate(response http.ResponseWriter, request *http.Request) {
	if dashboard.rootCertificate == nil {
		http.Error(response, localizedMessage(request, "uiEnableLocalHTTPSBeforeDownloadingItsCertificate"), http.StatusNotFound)
		return
	}
	content, err := dashboard.rootCertificate()
	if err != nil {
		http.Error(response, localizedMessage(request, "uiEnableLocalHTTPSBeforeDownloadingItsCertificate"), http.StatusNotFound)
		return
	}
	response.Header().Set("Content-Type", "application/x-pem-file")
	response.Header().Set("Content-Disposition", `attachment; filename="beacon-local-ca.pem"`)
	response.Header().Set("X-Content-Type-Options", "nosniff")
	response.Header().Set("Content-Length", strconv.Itoa(len(content)))
	response.WriteHeader(http.StatusOK)
	if request.Method != http.MethodHead {
		_, _ = response.Write(content)
	}
}

func (dashboard *handler) serveNetworkChangeDismiss(response http.ResponseWriter, request *http.Request) {
	if !dashboard.authorizeMutation(response, request) {
		return
	}
	if dashboard.dismissNetworkChange == nil {
		http.Error(response, localizedMessage(request, "uiAddressChangeNoticesAreNotAvailable"), http.StatusServiceUnavailable)
		return
	}
	if err := dashboard.dismissNetworkChange(); err != nil {
		http.Error(response, localizedMessage(request, "uiBeaconCouldNotDismissThisNotice"), http.StatusInternalServerError)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

func (dashboard *handler) serveFunnelChange(response http.ResponseWriter, request *http.Request) {
	if !dashboard.authorizeMutation(response, request) {
		return
	}
	slug := strings.TrimPrefix(request.URL.Path, "/_beacon/api/sharing/funnel/")
	if slug == "" || strings.Contains(slug, "/") || !dashboard.hasApp(slug) {
		http.NotFound(response, request)
		return
	}
	request.Body = http.MaxBytesReader(response, request.Body, 4<<10)
	var payload struct {
		Confirmation string `json:"confirmation"`
		Enabled      *bool  `json:"enabled"`
	}
	decoder := json.NewDecoder(request.Body)
	if err := decoder.Decode(&payload); err != nil && !errors.Is(err, io.EOF) {
		http.Error(response, localizedMessage(request, "uiTypeTheAppNameShownInThe"), http.StatusBadRequest)
		return
	}
	if dashboard.funnel == nil {
		http.Error(response, localizedMessage(request, "uiPublicSharingIsNotAvailableCheckThat"), http.StatusServiceUnavailable)
		return
	}
	if payload.Enabled != nil && !*payload.Enabled {
		if err := dashboard.funnel.Disable(request.Context(), slug); err != nil {
			http.Error(response, localizedMessage(request, "uiBeaconCouldNotStopPublicSharingTry"), http.StatusBadGateway)
			return
		}
		response.WriteHeader(http.StatusNoContent)
		return
	}
	if err := dashboard.funnel.Enable(request.Context(), slug, payload.Confirmation); err != nil {
		if errors.Is(err, discovery.ErrFunnelConfirmation) {
			http.Error(response, localizedMessage(request, "uiTypeTheAppNameShownInThe"), http.StatusBadRequest)
			return
		}
		http.Error(response, localizedMessage(request, "uiBeaconCouldNotStartPublicSharingCheck"), http.StatusBadGateway)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

func (dashboard *handler) serveTailscaleServeChange(response http.ResponseWriter, request *http.Request) {
	if !dashboard.authorizeMutation(response, request) {
		return
	}
	request.Body = http.MaxBytesReader(response, request.Body, 4<<10)
	var payload struct {
		Enabled *bool `json:"enabled"`
	}
	if err := json.NewDecoder(request.Body).Decode(&payload); err != nil || payload.Enabled == nil {
		http.Error(response, localizedMessage(request, "uiChooseWhetherTailnetHTTPSShouldBeOn"), http.StatusBadRequest)
		return
	}
	if dashboard.setTailscaleServe == nil {
		http.Error(response, localizedMessage(request, "uiTailnetHTTPSIsNotAvailable"), http.StatusServiceUnavailable)
		return
	}
	if err := dashboard.setTailscaleServe(request.Context(), *payload.Enabled); err != nil {
		http.Error(response, localizedMessage(request, "uiBeaconCouldNotChangeTailnetHTTPSDetail")+localizedDiagnostic(request, err), http.StatusBadGateway)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

func (dashboard *handler) hasApp(slug string) bool {
	for _, application := range dashboard.apps {
		if application.Slug == slug {
			return true
		}
	}
	return false
}

func (dashboard *handler) serveHealth(response http.ResponseWriter, request *http.Request) {
	content := []byte("ok\n")
	response.Header().Set("Content-Type", "text/plain; charset=utf-8")
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("Content-Length", strconv.Itoa(len(content)))
	response.WriteHeader(http.StatusOK)
	if request.Method == http.MethodHead {
		return
	}
	_, _ = response.Write(content)
}

func (dashboard *handler) serveStatus(response http.ResponseWriter, request *http.Request) {
	type ports struct {
		HTTP  int `json:"http"`
		HTTPS int `json:"https,omitempty"`
	}
	type networkStatus struct {
		LANIP  string               `json:"lan_ip,omitempty"`
		Change *discovery.LANChange `json:"change,omitempty"`
	}
	type publicSharingStatus struct {
		Slug      string    `json:"slug"`
		URL       string    `json:"url,omitempty"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	type sharingStatus struct {
		TailscaleServeEnabled bool                  `json:"tailscale_serve_enabled"`
		Public                []publicSharingStatus `json:"public"`
	}
	network := networkStatus{}
	sharing := sharingStatus{Public: []publicSharingStatus{}}
	httpsStatus := LocalHTTPSStatus{}
	if dashboard.localHTTPSStatus != nil {
		httpsStatus = dashboard.localHTTPSStatus()
		if httpsStatus.Diagnostic != nil {
			httpsStatus.Warning = localizedDiagnostic(request, httpsStatus.Diagnostic)
		}
	}
	var discoverySnapshot discovery.Snapshot
	if dashboard.discovery != nil {
		discoverySnapshot = dashboard.discovery()
		if discoverySnapshot.LANIP.IsValid() {
			network.LANIP = discoverySnapshot.LANIP.String()
		}
		network.Change = discoverySnapshot.LANChange
		sharing.TailscaleServeEnabled = discoverySnapshot.Tailscale.ServeEnabled
	}
	warnings := i18n.NoticeTexts(dashboard.warnings, i18n.Select(request))
	if dashboard.funnel != nil {
		active := dashboard.funnel.ActiveEntries()
		slugs := make([]string, 0, len(active))
		for slug := range active {
			slugs = append(slugs, slug)
		}
		sort.Strings(slugs)
		for _, slug := range slugs {
			publicURL := ""
			if discoverySnapshot.Tailscale.Host != "" {
				publicURL = tailscalePublicURL(discoverySnapshot.Tailscale.Host, slug)
			}
			sharing.Public = append(sharing.Public, publicSharingStatus{
				Slug:      slug,
				URL:       publicURL,
				ExpiresAt: active[slug].ExpiresAt.UTC(),
			})
			warnings = append(warnings, "public_sharing_active: "+localizedMessage(request, "publicUntil", slug, active[slug].ExpiresAt.UTC().Format(time.RFC3339)))
		}
	}
	payload := struct {
		Version       string           `json:"version"`
		Commit        string           `json:"commit"`
		UptimeSeconds int64            `json:"uptime_seconds"`
		Ports         ports            `json:"ports"`
		Network       networkStatus    `json:"network"`
		Sharing       sharingStatus    `json:"sharing"`
		HTTPS         LocalHTTPSStatus `json:"https"`
		Warnings      []string         `json:"warnings"`
		CSRFToken     string           `json:"csrf_token"`
		Update        UpdateNotice     `json:"update"`
	}{
		Version:       version.Version,
		Commit:        version.Commit,
		UptimeSeconds: int64(time.Since(dashboard.started).Seconds()),
		Ports:         ports{HTTP: requestHTTPPort(request), HTTPS: httpsStatus.Port},
		Network:       network,
		Sharing:       sharing,
		HTTPS:         httpsStatus,
		Warnings:      warnings,
		CSRFToken:     dashboard.csrfToken,
	}
	if dashboard.update != nil {
		payload.Update = dashboard.update()
	}
	dashboard.serveJSON(response, request, payload)
}

func tailscalePublicURL(host, slug string) string {
	authority := host
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		authority = "[" + host + "]"
	}
	return (&url.URL{Scheme: "https", Host: authority, Path: "/" + slug + "/"}).String()
}

func requestHTTPPort(request *http.Request) int {
	_, portText, err := net.SplitHostPort(request.Host)
	if err == nil {
		port, conversionErr := strconv.Atoi(portText)
		if conversionErr == nil {
			return port
		}
	}
	if request.TLS != nil {
		return 443
	}
	return 80
}

func (dashboard *handler) serveAppDetail(response http.ResponseWriter, request *http.Request) {
	slug := strings.TrimPrefix(request.URL.Path, "/_beacon/api/apps/")
	if slug == "" || strings.Contains(slug, "/") {
		http.NotFound(response, request)
		return
	}
	for _, entry := range dashboard.apps {
		if entry.Slug == slug {
			entry.Detection = entry.DetectionCopy.Text(i18n.Select(request), entry.Detection)
			warnings := i18n.NoticeTexts(dashboard.appWarnings[slug], i18n.Select(request))
			payload := struct {
				indexer.Entry
				Warnings []string `json:"warnings"`
			}{Entry: entry, Warnings: warnings}
			dashboard.serveJSON(response, request, payload)
			return
		}
	}
	http.NotFound(response, request)
}

type advertisedURL struct {
	Kind    string `json:"kind"`
	State   string `json:"state,omitempty"`
	URL     string `json:"url,omitempty"`
	Message string `json:"message,omitempty"`
}

func (dashboard *handler) serveAdvertisedURLs(response http.ResponseWriter, request *http.Request) {
	scheme := "http"
	if request.TLS != nil {
		scheme = "https"
	}
	if dashboard.discovery != nil {
		snapshot := dashboard.discovery()
		endpoints := snapshot.Endpoints(scheme, requestHTTPPort(request))
		advertised := make([]advertisedURL, 0, len(endpoints)+2)
		for _, endpoint := range endpoints {
			advertised = append(advertised, advertisedURL{Kind: endpoint.Kind, State: endpoint.State, URL: endpoint.URL, Message: endpoint.Localize(i18n.Select(request))})
		}
		if dashboard.localHTTPSStatus != nil {
			status := dashboard.localHTTPSStatus()
			if status.Enabled && status.Port > 0 && (scheme != "https" || requestHTTPPort(request) != status.Port) {
				for _, endpoint := range snapshot.Endpoints("https", status.Port) {
					if endpoint.Kind == "tailscale" {
						continue
					}
					advertised = append(advertised, advertisedURL{
						Kind:    "https-" + endpoint.Kind,
						URL:     endpoint.URL,
						Message: endpoint.Localize(i18n.Select(request)),
					})
				}
			}
		}
		dashboard.serveJSON(response, request, advertised)
		return
	}
	currentURL := scheme + "://" + request.Host + "/"
	dashboard.serveJSON(response, request, []advertisedURL{{Kind: "current", URL: currentURL}})
}

func (dashboard *handler) serveQR(response http.ResponseWriter, request *http.Request) {
	const maximumURLLength = 2_048
	target := request.URL.Query().Get("url")
	parsed, err := url.ParseRequestURI(target)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || len(target) > maximumURLLength {
		http.Error(response, localizedMessage(request, "uiChooseAValidHTTPOrHTTPSAddress"), http.StatusBadRequest)
		return
	}
	content, err := qrcode.Encode(target, qrcode.Medium, 256)
	if err != nil {
		http.Error(response, localizedMessage(request, "uiBeaconCouldNotCreateThatQRCode"), http.StatusInternalServerError)
		return
	}
	response.Header().Set("Content-Type", "image/png")
	response.Header().Set("Cache-Control", "private, max-age=300")
	response.Header().Set("Content-Length", strconv.Itoa(len(content)))
	response.WriteHeader(http.StatusOK)
	if request.Method == http.MethodHead {
		return
	}
	// #nosec G705 -- qrcode.Encode returns a binary PNG and the response is explicitly image/png.
	_, _ = response.Write(content)
}

func (dashboard *handler) serveJSON(response http.ResponseWriter, request *http.Request, value any) {
	dashboard.serveJSONStatus(response, request, value, http.StatusOK)
}

func (dashboard *handler) serveJSONStatus(response http.ResponseWriter, request *http.Request, value any, status int) {
	content, err := json.Marshal(value)
	if err != nil {
		http.Error(response, localizedMessage(request, "uiBeaconCouldNotEncodeItsAppIndex"), http.StatusInternalServerError)
		return
	}
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("Content-Length", strconv.Itoa(len(content)))
	response.WriteHeader(status)
	if request.Method == http.MethodHead {
		return
	}
	_, _ = response.Write(content)
}
