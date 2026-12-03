// Package gateway owns browser origins for remote sites within a Sites Run.
package gateway

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	"github.com/tanzir71/beacon/internal/sites/snapshot"
	"github.com/tanzir71/beacon/internal/sites/supervisor"
	"github.com/tanzir71/beacon/internal/squares"
)

const FreshFor = time.Minute
const probeEvery = 30 * time.Second

type Options struct {
	RoundTrip func(context.Context, string, *http.Request) (*http.Response, error)
	// Connected is a no-I/O current private-source/policy read, never discovery.
	Connected func(string) bool
	// Automatic probes use the existing cached OS idle/battery allowance. Nil
	// suppresses background I/O; deliberate opens and browser requests still work.
	ProbeAllowed func() bool
	Copy         func(context.Context, string, string) (snapshot.Verified, error)
	HasCopy      func(string, string, string) bool
	ReadCopy     func(context.Context, string, string, int64, int) ([]byte, error)
}

type Manager struct {
	ctx       context.Context
	cancel    context.CancelFunc
	options   Options
	mu        sync.Mutex // Never held across network, database, server Close or joins.
	entries   map[string]*entry
	closed    bool
	requests  chan struct{}
	wg        sync.WaitGroup
	closeOnce sync.Once
	errors    chan error
}

type entry struct {
	peerhttp.RemoteSite
	listener    net.Listener
	server      *http.Server
	next        time.Time
	copy        *snapshot.Verified
	mu          sync.Mutex
	closing     bool
	users       sync.WaitGroup
	done        chan struct{}
	cancel      context.CancelFunc
	once        sync.Once
	square      *squares.Site
	access      squares.Access
	scopeCtx    context.Context
	cancelScope context.CancelFunc
	stopScope   func() bool
	watchDone   func()
}

func New(ctx context.Context, options Options) *Manager {
	ctx, cancel := context.WithCancel(ctx)
	m := &Manager{ctx: ctx, cancel: cancel, options: options, entries: make(map[string]*entry), requests: make(chan struct{}, policy.MaxRequests), errors: make(chan error, 1)}
	if options.RoundTrip != nil {
		m.wg.Add(1)
		go m.maintain()
	}
	return m
}

func validPeer(value string) bool {
	b, err := hex.DecodeString(value)
	return err == nil && len(b) == 32 && hex.EncodeToString(b) == value
}
func validSlug(value string) bool {
	return value != "" && len(value) <= 512 && scanner.Slug(value) == value
}
func key(peer, slug string) string { return peer + "/" + slug }

func (m *Manager) begin(ctx context.Context) (context.Context, func(), error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.ctx.Err() != nil || m.options.RoundTrip == nil {
		return nil, nil, i18n.Errorf("sites.peerUnavailable")
	}
	select {
	case m.requests <- struct{}{}:
	default:
		return nil, nil, i18n.Errorf("sites.peerBusy")
	}
	m.wg.Add(1)
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(m.ctx, cancel)
	return ctx, func() { stop(); cancel(); <-m.requests; m.wg.Done() }, nil
}

func (m *Manager) Catalog(ctx context.Context, peer, after string) (peerhttp.Catalog, error) {
	if !validPeer(peer) || after != "" && !validSlug(after) {
		return peerhttp.Catalog{}, i18n.Errorf("sites.peerUnavailable")
	}
	ctx, release, err := m.begin(ctx)
	if err != nil {
		return peerhttp.Catalog{}, err
	}
	defer release()
	query := ""
	if after != "" {
		query = "after=" + url.QueryEscape(after)
	}
	return m.readCatalog(ctx, peer, query, after, "")
}

func (m *Manager) readCatalog(ctx context.Context, peer, query, after, exact string) (peerhttp.Catalog, error) {
	path := "/_beacon/sites"
	if query != "" {
		path += "?" + query
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+peer+path, nil)
	if err != nil {
		return peerhttp.Catalog{}, err
	}
	response, err := m.options.RoundTrip(ctx, peer, request)
	if err != nil {
		return peerhttp.Catalog{}, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return peerhttp.Catalog{}, i18n.Errorf("sites.peerUnavailable")
	}
	var catalog peerhttp.Catalog
	decoder := json.NewDecoder(io.LimitReader(response.Body, int64(policy.PeerHTTP().ResponseBytes)+1))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&catalog) != nil || decoder.Decode(new(any)) != io.EOF || len(catalog.Sites) > peerhttp.CatalogPage {
		return peerhttp.Catalog{}, peerhttp.ErrHTTP
	}
	previous := after
	for _, site := range catalog.Sites {
		if !validSlug(site.Slug) || site.Slug <= previous || exact != "" && site.Slug != exact || !utf8.ValidString(site.Name) || utf8.RuneCountInString(site.Name) > 120 || site.Type != "static" && site.Type != "command" && site.Type != "php" {
			return peerhttp.Catalog{}, peerhttp.ErrHTTP
		}
		previous = site.Slug
	}
	if catalog.Next != "" && (len(catalog.Sites) != peerhttp.CatalogPage || catalog.Next != previous) {
		return peerhttp.Catalog{}, peerhttp.ErrHTTP
	}
	return catalog, nil
}

// Open binds lazily only after a real site response; catalog text cannot create
// an advertised URL. The same tuple retains its port until this Run closes.
func (m *Manager) Open(ctx context.Context, peer, slug string) (peerhttp.RemoteSite, error) {
	if !validPeer(peer) || !validSlug(slug) {
		return peerhttp.RemoteSite{}, i18n.Errorf("sites.peerUnavailable")
	}
	ctx, release, err := m.begin(ctx)
	if err != nil {
		return peerhttp.RemoteSite{}, err
	}
	defer release()
	m.mu.Lock()
	existing := m.entries[key(peer, slug)]
	m.mu.Unlock()
	if existing != nil {
		if !m.probe(ctx, existing) {
			return m.openSaved(ctx, peer, slug)
		}
		return m.fact(existing), nil
	}
	// An exact metadata lookup cannot crawl other pages or miss a late slug.
	catalog, err := m.readCatalog(ctx, peer, "site="+url.QueryEscape(slug), "", slug)
	if err != nil {
		return m.openSaved(ctx, peer, slug)
	}
	var site peerhttp.Site
	for _, candidate := range catalog.Sites {
		if candidate.Slug == slug {
			site = candidate
			break
		}
	}
	if site.Slug == "" {
		return m.openSaved(ctx, peer, slug)
	}
	provisional := &entry{RemoteSite: peerhttp.RemoteSite{Peer: peer, Site: site}}
	return m.bind(ctx, provisional, key(peer, slug), true)
}

func (m *Manager) bind(ctx context.Context, provisional *entry, entryKey string, liveProbe bool) (peerhttp.RemoteSite, error) {
	m.mu.Lock()
	if m.closed || ctx.Err() != nil {
		m.mu.Unlock()
		return peerhttp.RemoteSite{}, i18n.Errorf("sites.peerUnavailable")
	}
	if other := m.entries[entryKey]; other != nil {
		m.mu.Unlock()
		return m.fact(other), nil
	}
	if len(m.entries) >= policy.MaxPeers {
		m.mu.Unlock()
		return peerhttp.RemoteSite{}, i18n.Errorf("sites.peerBusy")
	}
	m.mu.Unlock()
	listener, err := supervisor.AcquireGatewayListener(ctx)
	if err != nil {
		return peerhttp.RemoteSite{}, err
	}
	provisional.listener = listener
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	provisional.GatewayURL = "http://" + net.JoinHostPort(net.IPv4(127, 0, 0, 1).String(), port) + "/"
	provisional.LauncherURL = provisional.GatewayURL + "_beacon/launch"
	if liveProbe && !m.probe(ctx, provisional) {
		_ = listener.Close()
		if provisional.square != nil {
			return peerhttp.RemoteSite{}, i18n.Errorf("sites.peerUnavailable")
		}
		return m.openSaved(ctx, provisional.Peer, provisional.Slug)
	}
	entryCtx, entryCancel := context.WithCancel(m.ctx)
	provisional.cancel = entryCancel
	provisional.done = make(chan struct{})
	provisional.server = &http.Server{Handler: m.handler(provisional), ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 2 * time.Second, WriteTimeout: 6 * time.Second, IdleTimeout: 5 * time.Second, MaxHeaderBytes: policy.PeerHTTP().HeaderBytes, BaseContext: func(net.Listener) context.Context { return entryCtx }}
	m.mu.Lock()
	if m.closed || ctx.Err() != nil || provisional.square != nil && provisional.scopeCtx.Err() != nil || provisional.copy != nil && (m.options.HasCopy == nil || !m.options.HasCopy(provisional.Peer, provisional.Slug, provisional.SavedID)) {
		m.mu.Unlock()
		entryCancel()
		_ = listener.Close()
		return peerhttp.RemoteSite{}, i18n.Errorf("sites.peerUnavailable")
	}
	if other := m.entries[entryKey]; other != nil {
		m.mu.Unlock()
		entryCancel()
		_ = listener.Close()
		return m.fact(other), nil
	}
	if len(m.entries) >= policy.MaxPeers {
		m.mu.Unlock()
		entryCancel()
		_ = listener.Close()
		return peerhttp.RemoteSite{}, i18n.Errorf("sites.peerBusy")
	}
	m.entries[entryKey] = provisional
	m.wg.Add(1)
	if provisional.square != nil {
		m.wg.Add(1)
		provisional.watchDone = sync.OnceFunc(m.wg.Done)
		provisional.stopScope = context.AfterFunc(provisional.scopeCtx, func() {
			defer provisional.watchDone()
			m.mu.Lock()
			if m.entries[entryKey] == provisional {
				delete(m.entries, entryKey)
			}
			m.mu.Unlock()
			provisional.close()
		})
	}
	m.mu.Unlock()
	go func() {
		defer m.wg.Done()
		defer close(provisional.done)
		err := provisional.server.Serve(listener)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			m.offline(provisional)
			if m.ctx.Err() == nil {
				select {
				case m.errors <- err:
				default:
				}
			}
		}
	}()
	return m.fact(provisional), nil
}

func liveResponse(response *http.Response) bool {
	return response != nil && (response.StatusCode == http.StatusSwitchingProtocols || response.StatusCode >= 200 && response.StatusCode < 400)
}
func (m *Manager) mark(e *entry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	e.ObservedAt = now.Unix()
	e.ExpiresAt = now.Add(FreshFor).Unix()
	e.Live = true
	e.next = now.Add(probeEvery)
}
func (m *Manager) offline(e *entry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e.Live = false
	if e.copy != nil {
		e.Saved = false
	}
	e.ExpiresAt = 0
	e.next = time.Now().Add(probeEvery)
}

func (m *Manager) probe(ctx context.Context, e *entry) bool {
	if e.copy != nil {
		return m.fact(e).Saved
	}
	if e.square != nil {
		var release func()
		var err error
		ctx, release, err = e.access.Acquire(ctx)
		if err != nil {
			m.offline(e)
			return false
		}
		defer release()
		ctx, cancel := context.WithCancel(ctx)
		stop := context.AfterFunc(e.scopeCtx, cancel)
		defer func() { stop(); cancel() }()
		return m.probePath(ctx, e, e.square.Path()+"/")
	}
	return m.probePath(ctx, e, "/"+e.Slug+"/")
}

func (m *Manager) probePath(ctx context.Context, e *entry, path string) bool {
	request, err := http.NewRequestWithContext(peerhttp.SiteContext(ctx), http.MethodHead, "http://"+e.Peer+path, nil)
	if err != nil {
		return false
	}
	if e.GatewayURL != "" {
		request.Host = strings.TrimSuffix(strings.TrimPrefix(e.GatewayURL, "http://"), "/")
	}
	response, err := m.options.RoundTrip(ctx, e.Peer, request)
	if response != nil && response.Body != nil {
		_ = response.Body.Close()
	}
	if err != nil || !liveResponse(response) {
		m.offline(e)
		return false
	}
	m.mark(e)
	return true
}

func (m *Manager) Errors() <-chan error { return m.errors }

func (m *Manager) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return 0
	}
	return len(m.entries)
}

func (m *Manager) fact(e *entry) peerhttp.RemoteSite {
	m.mu.Lock()
	fact := e.RemoteSite
	closed := m.closed
	m.mu.Unlock()
	fact.Live = fact.Live && !closed && fact.ExpiresAt > time.Now().Unix() && m.options.Connected != nil && m.options.Connected(fact.Peer)
	if e.square != nil {
		fact.Live = fact.Live && e.scopeCtx.Err() == nil && e.access.Allowed()
	}
	fact.Saved = fact.Saved && !closed && m.options.HasCopy != nil && m.options.HasCopy(fact.Peer, fact.Slug, fact.SavedID)
	if !fact.Live {
		fact.ExpiresAt = 0
	}
	return fact
}

func (m *Manager) Snapshot() []peerhttp.RemoteSite {
	m.mu.Lock()
	entries := make([]*entry, 0, len(m.entries))
	for _, e := range m.entries {
		entries = append(entries, e)
	}
	m.mu.Unlock()
	result := make([]peerhttp.RemoteSite, 0, len(entries))
	for _, e := range entries {
		result = append(result, m.fact(e))
	}
	slices.SortFunc(result, func(a, b peerhttp.RemoteSite) int { return strings.Compare(key(a.Peer, a.Slug), key(b.Peer, b.Slug)) })
	return result
}

func (m *Manager) maintain() {
	defer m.wg.Done()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-m.ctx.Done():
			return
		case <-ticker.C:
		}
		if m.options.ProbeAllowed == nil || !m.options.ProbeAllowed() {
			continue
		}
		m.mu.Lock()
		var due *entry
		for _, e := range m.entries {
			if e.copy == nil && !time.Now().Before(e.next) && (due == nil || e.next.Before(due.next)) {
				due = e
			}
		}
		m.mu.Unlock()
		if due != nil {
			ctx, release, err := m.begin(m.ctx)
			if err == nil {
				m.probe(ctx, due)
				release()
			}
		}
	}
}

func (m *Manager) Close() {
	m.closeOnce.Do(func() {
		m.mu.Lock()
		m.closed = true
		m.cancel()
		entries := make([]*entry, 0, len(m.entries))
		for _, e := range m.entries {
			entries = append(entries, e)
		}
		m.mu.Unlock()
		for _, e := range entries {
			e.close()
		}
		m.wg.Wait()
	})
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func (m *Manager) handler(e *entry) http.Handler {
	proxy := &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(&url.URL{Scheme: "http", Host: e.Peer})
		r.Out.URL.Path = "/" + e.Slug + r.In.URL.Path
		if e.square != nil {
			r.Out.URL.Path = e.square.Path() + r.In.URL.Path
		}
		r.Out.URL.RawPath = ""
		r.Out.Host = r.In.Host
		peerhttp.StripRequest(r.Out.Header)
	},
		Transport: roundTripper(func(r *http.Request) (*http.Response, error) {
			r = r.WithContext(peerhttp.SiteContext(r.Context()))
			return m.options.RoundTrip(r.Context(), e.Peer, r)
		}),
		ModifyResponse: func(response *http.Response) error {
			peerhttp.ProtectResponse(response)
			if liveResponse(response) {
				m.mark(e)
			} else {
				m.offline(e)
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, _ error) {
			m.offline(e)
			peerhttp.Protect(w.Header())
			if e.square == nil && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
				if saved, err := m.openSaved(r.Context(), e.Peer, e.Slug); err == nil && saved.Saved {
					http.Redirect(w, r, saved.LauncherURL, http.StatusSeeOther)
					return
				}
			}
			http.Error(w, i18n.Text(i18n.Select(r), "sites.remoteOffline"), http.StatusBadGateway)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, release, err := m.begin(r.Context())
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		defer release()
		e.mu.Lock()
		if e.closing {
			e.mu.Unlock()
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		e.users.Add(1)
		e.mu.Unlock()
		defer e.users.Done()
		if e.square != nil {
			var releaseAccess func()
			ctx, releaseAccess, err = e.access.Acquire(ctx)
			if err != nil || e.scopeCtx.Err() != nil {
				if releaseAccess != nil {
					releaseAccess()
				}
				w.WriteHeader(http.StatusForbidden)
				return
			}
			defer releaseAccess()
			var cancel context.CancelFunc
			ctx, cancel = context.WithCancel(ctx)
			stop := context.AfterFunc(e.scopeCtx, cancel)
			defer func() { stop(); cancel() }()
		}
		r = r.WithContext(ctx)
		w.Header().Set("Cache-Control", "no-store")
		expected := strings.TrimSuffix(strings.TrimPrefix(e.GatewayURL, "http://"), "/")
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		ip := net.ParseIP(host)
		if err != nil || ip == nil || !ip.IsLoopback() || r.Host != expected {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.URL.Path == "/_beacon/launch" {
			m.launch(w, r, e)
			return
		}
		if m.serveResource(w, r) {
			return
		}
		peerhttp.Protect(w.Header())
		if !peerhttp.ValidPath(r.URL.Path) || peerhttp.WorkerRequest(r.Header) || strings.HasPrefix(r.URL.Path, "/_beacon/") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if e.copy != nil {
			m.serveSaved(w, r, e)
			return
		}
		// Finish the bounded request under the server's original short read
		// deadline before extending only the download/upgrade lifetime.
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, int64(policy.PeerHTTP().RequestBytes)))
		if err != nil || len(r.Trailer) != 0 {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				w.WriteHeader(http.StatusRequestEntityTooLarge)
			} else {
				w.WriteHeader(http.StatusBadRequest)
			}
			return
		}
		r.Body = http.NoBody
		if len(body) != 0 {
			r.Body = io.NopCloser(bytes.NewReader(body))
		}
		r.ContentLength = int64(len(body))
		r.TransferEncoding, r.Trailer = nil, nil
		deadline := time.Now().Add(time.Duration(policy.SiteHTTP().LifetimeMillis) * time.Millisecond)
		controller := http.NewResponseController(w)
		if controller.SetReadDeadline(deadline) != nil || controller.SetWriteDeadline(deadline) != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		proxy.ServeHTTP(w, r)
	})
}

// Port exposes the actual selected port for lifecycle verification, not config.
func Port(site peerhttp.RemoteSite) int {
	u, err := url.Parse(site.GatewayURL)
	if err != nil {
		return 0
	}
	value, _ := strconv.Atoi(u.Port())
	return value
}
