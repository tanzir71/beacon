// Package internet provides the policy boundary for owned WSS and resource HTTP. It
// performs no discovery and installs no application backend or default sources.
package internet

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/policy"
)

// ErrAdmission means the exact route, current policy or resource admission failed.
var ErrAdmission = i18n.Errorf("seeds.errorInternetTransport")

// Sources is the local, revocable approval and durable admission owner. None of
// these methods may resolve a hostname or open a socket. Operation and connection
// contexts are separate so a short store request cannot own a live connection.
type Sources interface {
	AuthorizeInternetSeedRouteFor(context.Context, context.Context, addressbook.InternetSeedRoute, time.Time) (context.Context, context.CancelFunc, error)
	ReserveInternetDial(context.Context, addressbook.InternetSeedRoute, time.Time) (*addressbook.InternetReservation, error)
	AuthorizeInternetDNSFor(context.Context, context.Context, *addressbook.InternetReservation, string, string, netip.AddrPort, time.Time) (context.Context, context.CancelFunc, error)
	GrantInternetDestination(context.Context, *addressbook.InternetReservation, netip.Addr, time.Time) (*addressbook.InternetPermit, error)
	ConsumeInternetPermitFor(context.Context, context.Context, *addressbook.InternetPermit, string, netip.Addr, time.Time) (context.Context, context.CancelFunc, error)
	InternetDialSucceeded(context.Context, *addressbook.InternetReservation, time.Time) error
}

// Transport retains the same shared counters across clients/service restarts.
// The caller owns the policy invocation context and cancels it on policy change.
type Transport struct {
	sources     Sources
	connections *policy.ConnectionBudget
	traffic     *policy.TrafficBudget
	allowed     func() bool
	trust       *tlsWorkspace
	// Unexported fixture hooks; no config, environment or public option can enable
	// private endpoints, change roots, or substitute the OS resolver's server.
	allowLocal bool
	roots      *x509.CertPool
	dnsServer  string
}

// Options supplies the invocation-owned managed state, without network settings.
type Options struct {
	// StateDirectory is the root's source-disjoint, kernel-locked managed state.
	// The native verifier stages public certificates here, never in OS temp or
	// a site tree. No verifier roots, executable or network target is configurable.
	StateDirectory string
}

// New allocates no network, store, goroutine or clock work. Both budgets must be
// the runtime's shared instances, including the one used by the LAN service.
func New(sources Sources, connections *policy.ConnectionBudget, traffic *policy.TrafficBudget, allowed func() bool, options ...Options) *Transport {
	t := &Transport{sources: sources, connections: connections, traffic: traffic, allowed: allowed}
	if len(options) == 1 {
		directory := options[0].StateDirectory
		if filepath.IsAbs(directory) && filepath.Clean(directory) == directory && filepath.Dir(directory) != directory {
			t.trust = &tlsWorkspace{directory: directory}
		}
	}
	return t
}

// Supported reports the installed offline trust/DNS implementation without I/O.
// Explicit fixture roots are available only in the test package variant.
func (t *Transport) Supported() bool {
	return t != nil && (t.roots != nil || runtime.GOOS == "windows" || runtime.GOOS == "linux" || runtime.GOOS == "darwin" && t.trust != nil)
}

// Client owns exactly one signed endpoint attempt, its HTTP upgrade and sockets.
// Close joins socket cleanup; cancelling the source/policy invocation also closes
// all its sockets. This is not a Nostr client or evidence of message delivery.
type Client struct {
	owner         *Transport
	route         addressbook.InternetSeedRoute
	endpoint      *url.URL
	ctx           context.Context
	cancel        context.CancelFunc
	http          *http.Client
	backend       *http.Transport
	tlsConfig     *tls.Config
	used          atomic.Bool
	upgraded      atomic.Bool
	succeeded     atomic.Bool
	reservation   *addressbook.InternetReservation
	resource      *addressbook.SeedResource
	active        *policy.ActiveTransfer
	mu            sync.Mutex
	conns         map[*guardedConn]struct{}
	closing       bool
	operations    sync.WaitGroup
	trafficGate   chan struct{}
	credit        *policy.TrafficCredit // protected by mu; actual chunks retain their own funding.
	startupFinish func()                // protected by mu; retained through SDK validation of the upgrade.
	creditChanged chan struct{}         // protected by mu; wakes native work already waiting for allowance.
}

// Client validates a live source without dialing. An empty/forged source or
// blocked policy cannot reach DNS. The context must belong to the current policy
// invocation, not just the short WebSocket handshake.
func (t *Transport) Client(ctx context.Context, route addressbook.InternetSeedRoute) (*Client, error) {
	return t.newClient(ctx, route, nil, nil)
}

func (t *Transport) newClient(ctx context.Context, route addressbook.InternetSeedRoute, resource *addressbook.SeedResource, active *policy.ActiveTransfer) (*Client, error) {
	if t == nil || t.sources == nil || t.connections == nil || t.traffic == nil || t.allowed == nil || !t.allowed() || ctx.Err() != nil {
		return nil, ErrAdmission
	}
	endpoint, err := url.Parse(route.URL)
	expectedScheme := "wss"
	if resource != nil {
		expectedScheme = "https"
	}
	if err != nil || endpoint.Scheme != expectedScheme || endpoint.Host == "" {
		return nil, ErrAdmission
	}
	lease, cancel, err := t.sources.AuthorizeInternetSeedRouteFor(ctx, ctx, route, time.Now())
	if err != nil {
		return nil, err
	}
	config, err := verifiedTLSConfig(lease, endpoint.Hostname(), t.roots, t.trust)
	if err != nil {
		cancel()
		return nil, err
	}
	c := &Client{owner: t, route: route, endpoint: endpoint, ctx: lease, cancel: cancel, tlsConfig: config, conns: make(map[*guardedConn]struct{})}
	c.resource, c.active = resource, active
	c.trafficGate = make(chan struct{}, 1)
	limits := policy.Internet()
	c.backend = &http.Transport{
		Proxy: nil, DialContext: func(context.Context, string, string) (net.Conn, error) { return nil, ErrAdmission },
		DialTLSContext: c.dialTLS, DisableKeepAlives: resource == nil, DisableCompression: true, ForceAttemptHTTP2: false,
		TLSNextProto:    map[string]func(string, *tls.Conn) http.RoundTripper{},
		MaxConnsPerHost: 1, MaxResponseHeaderBytes: limits.ResponseHeaderBytes,
		ResponseHeaderTimeout: time.Duration(limits.AttemptMillis) * time.Millisecond,
	}
	c.http = &http.Client{Transport: c, CheckRedirect: func(*http.Request, []*http.Request) error { return ErrAdmission }}
	return c, nil
}

// HTTP exposes the route-bound standard HTTP client for the existing WSS SDK.
func (c *Client) HTTP() *http.Client { return c.http }

// Context is the long source lease, including expiry/revocation/owner shutdown.
func (c *Client) Context() context.Context { return c.ctx }

// IsCurrent checks validated upgrade, source lease, policy and closing state
// without I/O. It grants no connection, destination or traffic reservation.
func (c *Client) IsCurrent(ctx context.Context) bool {
	if c == nil || ctx == nil || c.ctx == nil || c.owner == nil || c.owner.allowed == nil || !c.succeeded.Load() {
		return false
	}
	c.mu.Lock()
	closing := c.closing
	c.mu.Unlock()
	return !closing && c.route.ApprovalCurrent(time.Now()) && c.check(ctx) == nil
}

// HandshakeSucceeded is called only AFTER the WSS library validates the complete
// upgrade, not merely an HTTP 101. It resets the current retry's progression,
// never its durable due time, and provides no evidence of message delivery.
// Subsequent I/O on the verified stream may wait for the same byte allowance;
// source cancellation and native socket deadlines still interrupt that wait.
func (c *Client) HandshakeSucceeded(ctx context.Context) error {
	if !c.upgraded.Load() {
		return ErrAdmission
	}
	return c.sourceSucceeded(ctx)
}

func (c *Client) sourceSucceeded(ctx context.Context) error {
	if !c.beginOperation() {
		return ErrAdmission
	}
	defer c.operations.Done()
	if err := c.check(ctx); err != nil {
		return err
	}
	if c.succeeded.Load() {
		return nil
	}
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(c.ctx, cancel)
	defer func() { stop(); cancel() }()
	if err := c.owner.sources.InternetDialSucceeded(ctx, c.reservation, time.Now()); err != nil {
		return err
	}
	c.succeeded.Store(true)
	c.finishStartup()
	return nil
}

func (c *Client) finishStartup() {
	c.mu.Lock()
	finish := c.startupFinish
	c.startupFinish = nil
	c.mu.Unlock()
	if finish != nil {
		finish()
	}
}

// Never expose a network-capable native root pool. Windows uses its mandatory
// cache-only verification callback instead; macOS has a separate offline native
// callback and must never expose its network-capable pool. Linux's
// file-backed pool uses Go's offline certificate chain verifier.
func offlineSystemRoots() (*x509.CertPool, error) {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return nil, ErrAdmission
	}
	return x509.SystemCertPool()
}

func (c *Client) check(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := c.ctx.Err(); err != nil {
		return err
	}
	if !c.owner.allowed() {
		return ErrAdmission
	}
	return nil
}

func (c *Client) beginOperation() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closing {
		return false
	}
	c.operations.Add(1)
	return true
}

// RoundTrip refuses a changed scheme/host/path, credentials, proxies, redirects,
// non-upgrade requests, and a second request before any network activity.
func (c *Client) RoundTrip(req *http.Request) (*http.Response, error) {
	if c.resource != nil {
		return c.roundTripResource(req)
	}
	expected := *c.endpoint
	expected.Scheme = "https"
	if req == nil || req.URL == nil || req.URL.String() != expected.String() || req.Method != http.MethodGet || req.Host != "" && req.Host != expected.Host || req.Header.Get("Upgrade") != "websocket" || !strings.EqualFold(req.Header.Get("Connection"), "Upgrade") || req.Header.Get("Authorization") != "" || req.Header.Get("Proxy-Authorization") != "" || req.Header.Get("Cookie") != "" {
		return nil, ErrAdmission
	}
	if err := c.check(req.Context()); err != nil {
		return nil, err
	}
	if !c.used.CompareAndSwap(false, true) {
		return nil, ErrAdmission
	}
	if !c.beginOperation() {
		return nil, ErrAdmission
	}
	defer c.operations.Done()
	ctx, cancel := context.WithTimeout(req.Context(), time.Duration(policy.Internet().AttemptMillis)*time.Millisecond)
	stop := context.AfterFunc(c.ctx, cancel)
	defer func() { stop(); cancel() }()
	finish, ok := c.owner.traffic.BeginHandshake()
	if !ok {
		return nil, ErrAdmission
	}
	c.mu.Lock()
	if c.closing {
		c.mu.Unlock()
		finish()
		return nil, ErrAdmission
	}
	c.startupFinish = finish
	c.mu.Unlock()
	defer func() {
		if !c.upgraded.Load() {
			c.finishStartup()
		}
	}()
	reservation, err := c.owner.sources.ReserveInternetDial(ctx, c.route, time.Now())
	if err != nil {
		return nil, err
	}
	if !reservation.Granted() {
		return nil, ErrAdmission
	}
	c.reservation = reservation
	response, err := c.backend.RoundTrip(req.Clone(ctx))
	if err != nil {
		_ = c.shutdown()
		return nil, err
	}
	if response.StatusCode != http.StatusSwitchingProtocols {
		_ = response.Body.Close()
		_ = c.shutdown()
		return nil, ErrAdmission
	}
	c.upgraded.Store(true)
	return response, nil
}

// Close retires sockets synchronously before their shared capacity is released.
func (c *Client) Close() error {
	err := c.shutdown()
	c.operations.Wait()
	return errors.Join(err, c.shutdown())
}

func (c *Client) shutdown() error {
	c.mu.Lock()
	c.closing = true
	c.mu.Unlock()
	c.cancel()
	c.backend.CloseIdleConnections()
	c.mu.Lock()
	owned := make([]*guardedConn, 0, len(c.conns))
	for conn := range c.conns {
		owned = append(owned, conn)
	}
	c.mu.Unlock()
	var result error
	for _, conn := range owned {
		result = errors.Join(result, conn.Close())
	}
	c.finishStartup()
	return result
}

func (c *Client) permittedAddress(address netip.Addr) bool {
	if !address.IsValid() || address.Zone() != "" {
		return false
	}
	address = address.Unmap()
	if c.owner.allowLocal {
		return address.IsGlobalUnicast() || address.IsLoopback()
	}
	if !address.IsGlobalUnicast() || address.IsPrivate() || address.IsLoopback() || address.IsLinkLocalUnicast() {
		return false
	}
	interfaces, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, item := range interfaces {
		prefix, err := netip.ParsePrefix(item.String())
		if err == nil && prefix.Addr().Unmap() == address {
			return false
		}
	}
	return true
}

func (c *Client) resolve(ctx context.Context) (netip.Addr, error) {
	host := c.endpoint.Hostname()
	if address, err := netip.ParseAddr(host); err == nil {
		if !c.permittedAddress(address) {
			return netip.Addr{}, ErrAdmission
		}
		return address.Unmap(), nil
	}
	addresses, err := c.lookup(ctx, host+".")
	if err != nil {
		return netip.Addr{}, err
	}
	if len(addresses) == 0 || len(addresses) > policy.Internet().DNSAnswers {
		return netip.Addr{}, ErrAdmission
	}
	for index, address := range addresses {
		if !c.permittedAddress(address) {
			return netip.Addr{}, ErrAdmission
		}
		addresses[index] = address.Unmap()
	}
	slices.SortFunc(addresses, func(a, b netip.Addr) int { return a.Compare(b) })
	// One selected, pinned IP. No hidden family fallback or second DNS lookup.
	return addresses[0], nil
}

func (c *Client) dialTLS(ctx context.Context, network, target string) (net.Conn, error) {
	if !c.beginOperation() {
		return nil, ErrAdmission
	}
	defer c.operations.Done()
	ctx, cancel := context.WithTimeout(ctx, time.Duration(policy.Internet().AttemptMillis)*time.Millisecond)
	stop := context.AfterFunc(c.ctx, cancel)
	defer func() { stop(); cancel() }()
	port := c.endpoint.Port()
	if port == "" {
		port = "443"
	}
	if network != "tcp" || target != net.JoinHostPort(c.endpoint.Hostname(), port) {
		return nil, ErrAdmission
	}
	if err := c.check(ctx); err != nil {
		return nil, err
	}
	address, err := c.resolve(ctx)
	if err != nil {
		return nil, err
	}
	kind := policy.InternetConnection
	if c.resource != nil {
		// Short resource HTTP shares the ordinary cap; the four-slot sublimit
		// belongs to long-lived WSS relays, including their pending upgrades.
		kind = policy.AuxiliaryConnection
	}
	conn, err := c.open(ctx, "tcp", net.JoinHostPort(address.String(), port), kind, func() (context.Context, context.CancelFunc, error) {
		if !c.permittedAddress(address) {
			return nil, nil, ErrAdmission
		}
		permit, err := c.owner.sources.GrantInternetDestination(ctx, c.reservation, address, time.Now())
		if err != nil {
			return nil, nil, err
		}
		return c.owner.sources.ConsumeInternetPermitFor(ctx, c.ctx, permit, c.route.URL, address, time.Now())
	})
	if err != nil {
		return nil, err
	}
	config, err := bindTLSContext(ctx, c.tlsConfig, c.owner.trust)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	secured := tls.Client(conn, config)
	if err := secured.HandshakeContext(ctx); err != nil {
		_ = secured.Close()
		return nil, err
	}
	if err := c.check(ctx); err != nil {
		_ = secured.Close()
		return nil, err
	}
	return secured, nil
}

func (c *Client) open(ctx context.Context, network, target string, kind policy.ConnectionKind, authorize func() (context.Context, context.CancelFunc, error)) (net.Conn, error) {
	if !c.beginOperation() {
		return nil, ErrAdmission
	}
	defer c.operations.Done()
	if err := c.check(ctx); err != nil {
		return nil, err
	}
	release, ok := c.owner.connections.Acquire(kind)
	if !ok {
		return nil, ErrAdmission
	}
	lease, cancel, err := authorize()
	if err != nil {
		release()
		return nil, err
	}
	dialCtx, cancelDial := context.WithCancel(ctx)
	stop := context.AfterFunc(lease, cancelDial)
	stopClient := context.AfterFunc(c.ctx, cancelDial)
	defer func() { stop(); stopClient(); cancelDial() }()
	if err := c.check(dialCtx); err != nil {
		cancel()
		release()
		return nil, err
	}
	dialer := &net.Dialer{KeepAlive: -1}
	// Only a numeric, already admitted destination ever reaches the OS dialer.
	raw, err := dialer.DialContext(dialCtx, network, target)
	if err != nil {
		cancel()
		release()
		return nil, err
	}
	guard := &guardedConn{Conn: raw, client: c, ctx: lease, cancel: cancel, release: release}
	c.mu.Lock()
	if c.ctx.Err() != nil || lease.Err() != nil {
		c.mu.Unlock()
		_ = guard.Close()
		return nil, ErrAdmission
	}
	c.conns[guard] = struct{}{}
	c.mu.Unlock()
	context.AfterFunc(lease, func() { _ = guard.Close() })
	return guard, nil
}
