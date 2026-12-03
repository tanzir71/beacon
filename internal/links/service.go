// Package links provides authenticated, bounded peer delivery with a LAN-only
// default and explicitly admitted signed wider-network routes.
package links

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"io"
	"net/http"
	"net/netip"
	"sort"
	"sync"
	"time"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcec/v2/schnorr"
	libp2p "github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"
	"github.com/libp2p/go-libp2p/core/transport"
	"github.com/libp2p/go-libp2p/p2p/discovery/mdns"
	"github.com/libp2p/go-libp2p/p2p/host/peerstore/pstoremem"
	rcmgr "github.com/libp2p/go-libp2p/p2p/host/resource-manager"
	"github.com/libp2p/go-libp2p/p2p/muxer/yamux"
	"github.com/libp2p/go-libp2p/p2p/net/swarm"
	"github.com/libp2p/go-libp2p/p2p/security/noise"
	"github.com/libp2p/go-libp2p/p2p/transport/quicreuse"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/links/router"
	"go.uber.org/fx"
)

const deliveryProtocol protocol.ID = "/beacon/lan-events/1.0.0"

var (
	// ErrNotRunning indicates that Run has not made the service available.
	ErrNotRunning = i18n.Errorf("transport.errorLinksServiceNotRunning")
	// ErrBusy indicates that bounded request capacity is exhausted.
	ErrBusy = i18n.Errorf("transport.errorLinksRequestCapacityExhausted")
	// ErrTooLarge indicates a payload larger than MaxPayload.
	ErrTooLarge = i18n.Errorf("transport.errorLinksPayloadExceeds256KiB")
	// ErrPeerUnavailable indicates missing or mismatched authenticated evidence.
	ErrPeerUnavailable = i18n.Errorf("transport.errorLinksNoAuthenticatedLANPeerForRecipient")
	// ErrRejected indicates a negative recipient ACK, never a successful write.
	ErrRejected = i18n.Errorf("transport.errorLinksRecipientDidNotAcceptPayload")
)

// Options binds an installation identity and durable event receiver to links.
type Options struct {
	Identity *identity.Identity
	// DisplayName is reserved for a future signed profile introduction. B1
	// publishes only a peer-ID label, never an unverified name or mDNS name.
	DisplayName string
	// Receive must validate/persist the opaque signed Nostr event before
	// returning nil. It must honor ctx and must not synchronously await Run.
	// sender is derived from the authenticated transport key, not necessarily
	// the author of an enclosed gift-wrapped event.
	Receive func(ctx context.Context, sender string, payload []byte) error
	// ReceiveVia adds the authenticated connection family at the same boundary.
	ReceiveVia func(ctx context.Context, family, sender string, payload []byte) error
	// ReceiveHosted is a distinct secured host-forwarding boundary. The Events
	// owner verifies the phone-authored host binding and SDK author/recipient.
	ReceiveHosted func(ctx context.Context, family, securedHost string, payload []byte) ([]byte, error)
	// PeerAvailable receives a best-effort local hint once per newly observed
	// authenticated connection. A full/unread channel never blocks Links.
	PeerAvailable chan<- string
	// Records is the owned local address book; no network query is made to load it.
	Records RecordSource
	// AllowOutbound reads current Beacon-family delivery policy without I/O.
	// LAN dial and incoming admission both honor it; nil keeps LAN enabled.
	AllowOutbound func() bool
	// AllowWAN reads ordinary Internet-family delivery permission. Approved
	// Beacon topology and explicit public-role/callback control remain separate.
	// nil keeps standalone outgoing routing LAN-only. Personal wider reception
	// additionally requires the current Records owner's session consent.
	AllowWAN func() bool
	// AllowMailbox permits current signed/approved mailbox sources and separately
	// introduced relay infrastructure. It grants neither private delivery nor discovery.
	AllowMailbox func() bool
	// Connections shares the ordinary cap with other connection families and
	// survives Run restarts. nil creates a standalone budget without I/O.
	Connections *policy.ConnectionBudget
	// Traffic is shared with the other WAN socket owners across Run restarts.
	Traffic *policy.TrafficBudget
	// Lighthouse is explicit permission in this app session, never a saved setting.
	Lighthouse *lighthouse.Session
	// RouterMapping is a separate, session-only permission. It never increases
	// lighthouse capacity or authorizes arbitrary local/router destinations.
	RouterMapping *router.Session
	RouterFactory router.Factory
	Mailbox       MailboxBackend
	// ServePeerHTTP serves only explicitly shared sites to the secured identity.
	// It must honor ctx and must never dispatch to the dashboard/local API.
	ServePeerHTTP func(context.Context, string, http.ResponseWriter, *http.Request)
}

// Peer is fresh evidence of an authenticated stream, not human verification.
type Peer struct {
	PeerID         string    `json:"peerID"`
	NostrPublicKey string    `json:"nostrPublicKey"`
	DisplayName    string    `json:"displayName"`
	Addresses      []string  `json:"addresses"`
	LastSeen       time.Time `json:"lastSeen"`
	Evidence       string    `json:"evidence"`
	Family         string    `json:"family,omitempty"`
	Families       []string  `json:"families,omitempty"`
}

// Service owns one independently restartable peer transport scope.
type Service struct {
	opts    Options
	mu      sync.Mutex
	running bool
	scope   *serviceScope
	// Package-private test injection; production always enables local mDNS.
	listenForTest             []ma.Multiaddr
	disableMDNSForTest        bool
	mdnsServiceForTest        string
	datagramsForTest          *datagramSettings
	resourceTraceForTest      rcmgr.TraceReporter
	observationPrivateForTest bool
	holePunchPrivateForTest   bool
	holePunchImmediateForTest bool
	lastBroadcast             time.Time
	exchangeBudget            exchangeBudget
}

type serviceScope struct {
	ctx             context.Context
	localID         peer.ID
	h               host.Host
	gater           *lanGater
	mu              sync.Mutex
	closing         bool
	wg              sync.WaitGroup
	requests        chan struct{}
	found           chan peer.AddrInfo
	peers           map[string]Peer
	observed        map[string]Peer                   // fresh stream evidence per live connection
	reachLists      []*addressbook.SeedReachAuthority // immutable classification metadata, not dial permits
	httpPaths       map[string]httpPathChoice         // invocation-only, never source authority
	httpFailures    map[string]time.Time              // bounded failed-route retry allowance
	datagrams       *datagramScope
	failures        chan error
	introductions   map[peer.ID]*pendingIntroduction
	exchange        *recordExchangeScope
	spoken          *spokenScope
	observation     *observationScope
	relay           *relayScope
	relayClient     *relayClientScope
	holePunch       *holePunchScope
	routerMapping   *routerMappingScope
	routingWake     chan struct{}
	seedRoutingWake chan struct{}
	policyWake      chan struct{}
	peerAvailable   chan<- string
}

type pendingIntroduction struct {
	cancel   context.CancelFunc
	done     chan struct{}
	explicit bool
}

func (r *serviceScope) beginIntroduction(ctx context.Context, id peer.ID, explicit bool) (context.Context, func(), error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		r.mu.Lock()
		active := r.introductions[id]
		if active == nil {
			if r.introductions == nil {
				r.introductions = make(map[peer.ID]*pendingIntroduction)
			}
			owned, cancel := context.WithCancel(ctx)
			active = &pendingIntroduction{cancel: cancel, done: make(chan struct{}), explicit: explicit}
			r.introductions[id] = active
			r.mu.Unlock()
			return owned, func() {
				cancel()
				r.mu.Lock()
				defer r.mu.Unlock()
				delete(r.introductions, id)
				close(active.done)
			}, nil
		}
		if !explicit {
			r.mu.Unlock()
			return nil, nil, ErrBusy
		}
		if !active.explicit {
			active.cancel()
		}
		r.mu.Unlock()
		select {
		case <-active.done:
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
	}
}

// NewService does not open sockets, start workers, or mutate the identity.
func NewService(opts Options) *Service {
	if opts.Connections == nil {
		opts.Connections = policy.NewConnectionBudget()
	}
	if opts.Traffic == nil {
		opts.Traffic = policy.NewTrafficBudget()
	}
	return &Service{opts: opts}
}

// Ready reports that Run has started its host, mDNS and discovery worker.
func (s *Service) Ready() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.scope != nil && s.scope.ctx.Err() == nil
}

// Addresses returns up to four owned listener, observed or live reserved relay
// addresses carrying this host's /p2p identity. Advertisements alone do not
// establish direct reachability or permission to contact their owner.
func (s *Service) Addresses() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := []string{}
	r := s.scope
	if r == nil || r.ctx.Err() != nil {
		return result
	}
	var local []ma.Multiaddr
	for _, addr := range r.h.Addrs() {
		if r.gater.advertiseOwned(addr) {
			local = append(local, addr)
		}
	}
	if r.observation != nil {
		if candidates := r.observation.publicationCandidates(); len(candidates) > 0 {
			var chosen []ma.Multiaddr
			for _, address := range append(candidates, local...) {
				duplicate := false
				for _, current := range chosen {
					duplicate = duplicate || current.Equal(address)
				}
				if !duplicate && len(chosen) < maxPublicAddresses {
					chosen = append(chosen, address)
				}
			}
			local = chosen
		}
	}
	if r.routerMapping != nil {
		if mapped := r.routerMapping.publicationCandidates(); len(mapped) > 0 {
			var chosen []ma.Multiaddr
			appendUnique := func(address ma.Multiaddr) {
				for _, current := range chosen {
					if current.Equal(address) {
						return
					}
				}
				if len(chosen) < maxPublicAddresses {
					chosen = append(chosen, address)
				}
			}
			// Retain a concrete LAN path alongside the mapped QUIC/TCP routes.
			for _, candidate := range r.gater.rankAddresses(append([]ma.Multiaddr(nil), r.h.Addrs()...)) {
				first, _ := ma.SplitFirst(candidate.Addr)
				ip, _ := netip.ParseAddr(first.Value())
				if r.gater.permits(candidate.Addr) && !ip.IsLoopback() {
					appendUnique(candidate.Addr)
					break
				}
			}
			for _, candidate := range r.gater.rankAddresses(mapped) {
				appendUnique(candidate.Addr)
			}
			for _, address := range local {
				appendUnique(address)
			}
			local = chosen
		}
	}
	if r.relayClient != nil {
		if candidate := r.relayClient.publicationCandidate(); candidate != nil {
			local = append([]ma.Multiaddr{candidate}, local...)
			if len(local) > maxPublicAddresses {
				local = local[:maxPublicAddresses]
			}
		}
	}
	if len(local) == 0 {
		return result // The SDK otherwise returns a peer-ID-only non-endpoint.
	}
	addrs, err := peer.AddrInfoToP2pAddrs(&peer.AddrInfo{ID: r.localID, Addrs: local})
	if err != nil {
		return result
	}
	for _, addr := range addrs {
		if len(addr.String()) <= maxAddressLength {
			result = append(result, addr.String())
		}
	}
	sort.Strings(result)
	if len(result) > maxPublicAddresses {
		result = result[:maxPublicAddresses]
	}
	return result
}

// ConnectLAN authenticates an explicit LAN introduction using the same policy,
// resource admission and handshake as mDNS. Addresses may be bare direct-IP
// multiaddrs or end in /p2p/<peerID>; every address must pass LAN policy.
// A successful introduction establishes reciprocal peer-ID/Nostr-key evidence,
// not a verified display name, event delivery ACK, or internet reachability.
func (s *Service) ConnectLAN(ctx context.Context, peerID string, addresses []string) error {
	s.mu.Lock()
	r := s.scope
	if r == nil || r.ctx.Err() != nil {
		s.mu.Unlock()
		return ErrNotRunning
	}
	s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(peerID) == 0 || len(peerID) > maxPeerIDLength || len(addresses) == 0 || len(addresses) > maxPublicAddresses {
		return i18n.Errorf("transport.errorLinksIntroductionRequiresAPeerIDAndOneToFourBoundedAddresses")
	}
	id, err := peer.Decode(peerID)
	if err != nil {
		return i18n.Errorf("transport.errorLinksInvalidIntroductionPeerID", err)
	}
	if id == r.localID {
		return i18n.Errorf("transport.errorLinksCannotIntroduceOwnPeerID")
	}
	info := peer.AddrInfo{ID: id}
	for _, text := range addresses {
		if len(text) == 0 || len(text) > maxAddressLength {
			return i18n.Errorf("transport.errorLinksIntroductionAddressExceedsLengthBound")
		}
		addr, err := ma.NewMultiaddr(text)
		if err != nil {
			return i18n.Errorf("transport.errorLinksInvalidIntroductionAddress", err)
		}
		transport, last := ma.SplitLast(addr)
		if last.Protocol().Code == ma.P_P2P {
			claimed, err := peer.Decode(last.Value())
			if err != nil || claimed != id {
				return i18n.Errorf("transport.errorLinksIntroductionAddressPeerIDMismatch")
			}
			addr = transport
		}
		if !r.gater.permits(addr) {
			return errLANOnly
		}
		info.Addrs = append(info.Addrs, addr)
	}
	return s.introduce(ctx, r, info, true)
}

// Peers returns copied, fresh evidence for currently connected peers.
func (s *Service) Peers() []Peer {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.peersLocked(time.Now())
}

// PrivatePeerFamilies returns independent fresh observations per connection,
// so a newer LAN answer cannot refresh an older Internet family's evidence.
// It observes current admission and performs no I/O or discovery.
func (s *Service) PrivatePeerFamilies(maxAge time.Duration) []Peer {
	s.mu.Lock()
	r := s.scope
	s.mu.Unlock()
	result := []Peer{}
	if r == nil || r.ctx.Err() != nil || maxAge <= 0 {
		return result
	}
	maxAge = min(maxAge, peerFreshness)
	r.mu.Lock()
	observed := make(map[string]Peer, len(r.observed))
	for id, peer := range r.observed {
		observed[id] = peer
	}
	r.mu.Unlock()
	now := time.Now()
	for _, conn := range r.h.Network().Conns() {
		peer, ok := observed[conn.ID()]
		if !ok || conn.IsClosed() || now.Sub(peer.LastSeen) < 0 || now.Sub(peer.LastSeen) >= maxAge || !r.gater.privateConnectionAllowed(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr()) {
			continue
		}
		peer.Addresses = append([]string(nil), peer.Addresses...)
		peer.Family = r.gater.connectionFamily(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr())
		peer.Evidence = peerFamilyEvidence(peer.Family, r.gater.permits(conn.RemoteMultiaddr()))
		peer.Families = []string{peer.Family}
		result = append(result, peer)
	}
	if r.ctx.Err() != nil {
		return []Peer{}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Family != result[j].Family {
			return result[i].Family < result[j].Family
		}
		if result[i].NostrPublicKey != result[j].NostrPublicKey {
			return result[i].NostrPublicKey < result[j].NostrPublicKey
		}
		return result[i].LastSeen.After(result[j].LastSeen)
	})
	return result
}

func (s *Service) peersLocked(now time.Time) []Peer {
	result := []Peer{}
	if s.scope == nil || s.scope.ctx.Err() != nil {
		return result
	}
	s.scope.mu.Lock()
	defer s.scope.mu.Unlock()
	active := make(map[string]network.Conn)
	for _, conn := range s.scope.h.Network().Conns() {
		if !conn.IsClosed() && s.scope.gater.connectionAllowed(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr()) {
			active[conn.ID()] = conn
		}
	}
	byPeer := make(map[string]Peer)
	for id, observed := range s.scope.observed {
		conn := active[id]
		if conn == nil || now.Sub(observed.LastSeen) > peerFreshness {
			delete(s.scope.observed, id)
			continue
		}
		observed.Family = s.scope.gater.connectionFamily(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr())
		observed.Evidence = peerFamilyEvidence(observed.Family, s.scope.gater.permits(conn.RemoteMultiaddr()))
		current, known := byPeer[observed.NostrPublicKey]
		families := current.Families
		found := false
		for _, family := range families {
			found = found || family == observed.Family
		}
		if !found {
			families = append(families, observed.Family)
		}
		if !known || observed.LastSeen.After(current.LastSeen) {
			current = observed
		}
		current.Families = families
		byPeer[observed.NostrPublicKey] = current
	}
	for _, current := range byPeer {
		current.Addresses = append([]string(nil), current.Addresses...)
		sort.Strings(current.Families)
		result = append(result, current)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].PeerID < result[j].PeerID })
	return result
}

func newResourceManager(extra ...rcmgr.Option) (network.ResourceManager, error) {
	return newResourceManagerForConnections(MaxConnections, extra...)
}

func newResourceManagerForConnections(capacity int, extra ...rcmgr.Option) (network.ResourceManager, error) {
	fd := 64
	if capacity != policy.LighthouseConnections {
		capacity = MaxConnections
	} else {
		fd = 2 * capacity
	}
	connections := rcmgr.LimitVal(capacity) // Fixed profiles above are 32 or 512.
	limit := rcmgr.ResourceLimits{Conns: connections, ConnsInbound: connections, ConnsOutbound: connections,
		Streams: maxStreams, StreamsInbound: maxStreams, StreamsOutbound: maxStreams, FD: rcmgr.LimitVal(fd), Memory: 32 << 20}
	limits := rcmgr.PartialLimitConfig{
		System: limit, Transient: limit,
		PeerDefault:     rcmgr.ResourceLimits{Conns: 2, ConnsInbound: 2, ConnsOutbound: 2, Streams: 8, StreamsInbound: 8, StreamsOutbound: 8},
		ProtocolDefault: rcmgr.ResourceLimits{Streams: maxStreams, StreamsInbound: maxStreams, StreamsOutbound: maxStreams},
	}.Build(rcmgr.DefaultLimits.AutoScale())
	return rcmgr.NewResourceManager(rcmgr.NewFixedLimiter(limits), append([]rcmgr.Option{rcmgr.WithMetricsDisabled()}, extra...)...)
}

// Run owns and joins the host, local mDNS, discovery worker, and requests.
// It can be called again after returning, preserving the installation key.
// Cancellation is a clean shutdown, reported as nil.
func (s *Service) Run(ctx context.Context) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return i18n.Errorf("transport.errorLinksAlreadyRunning")
	}
	s.running = true
	s.mu.Unlock()
	defer func() { s.mu.Lock(); s.running = false; s.mu.Unlock() }()
	if s.opts.Identity == nil || s.opts.Identity.Libp2pPrivateKey() == nil {
		return i18n.Errorf("transport.errorLinksInstallationIdentityRequired")
	}
	if ctx.Err() != nil {
		return nil
	}
	gater, listen, err := interfacePolicy()
	if err != nil {
		return err
	}
	gater.allowOutbound = s.opts.AllowOutbound
	gater.allowWAN = s.opts.AllowWAN
	gater.allowMailbox = s.opts.AllowMailbox
	if choices, ok := s.opts.Records.(interface{ IncomingAllowed(string) bool }); ok {
		gater.incomingChoice = choices.IncomingAllowed
	}
	gater.traffic = s.opts.Traffic
	gater.lifetime = ctx
	gater.lighthouse = s.captureLighthouse()
	if gater.lighthouse.Enabled() {
		if _, ok := s.opts.Records.(roleExchangeStore); !ok {
			return i18n.Errorf("lighthouse.errorUnavailable")
		}
		owned, cancelPublic := context.WithCancel(ctx)
		stop := context.AfterFunc(gater.lighthouse.Context, cancelPublic)
		defer func() { stop(); cancelPublic() }()
		gater.publicContext = owned
		retire, ok := s.opts.Connections.AcquireLighthouse(owned)
		if !ok {
			return ErrBusy
		}
		defer retire()
		gater.connectionLimit = policy.LighthouseConnections
	}
	if s.listenForTest != nil {
		listen = s.listenForTest
		gater.prefixes = nil
		gater.broadcastPrefixes = nil
	}
	var resourceOptions []rcmgr.Option
	if s.resourceTraceForTest != nil {
		resourceOptions = append(resourceOptions, rcmgr.WithTraceReporter(s.resourceTraceForTest))
	}
	rm, err := newResourceManagerForConnections(gater.connectionCapacity(), resourceOptions...)
	if err != nil {
		return err
	}
	// Physical off-link admission keeps the shared WAN accounting even when a
	// later authenticated topology observation classifies delivery as Beacon.
	rm = shareConnectionBudget(rm, s.opts.Connections, func(address ma.Multiaddr) bool { return !gater.permits(address) })
	ps, err := pstoremem.NewPeerstore(pstoremem.WithMaxAddresses(gater.peerCapacity()*maxAddresses),
		pstoremem.WithMaxAddressesPerPeer(maxAddresses), pstoremem.WithMaxSignedPeerRecords(gater.peerCapacity()),
		pstoremem.WithMaxProtocols(32))
	if err != nil {
		_ = rm.Close()
		return err
	}
	defer func() { _ = ps.Close() }()
	var commonUpgrader transport.Upgrader
	h, err := libp2p.New(
		libp2p.WithFxOption(fx.Populate(&commonUpgrader)),
		libp2p.Identity(s.opts.Identity.Libp2pPrivateKey()),
		libp2p.Peerstore(ps),
		libp2p.NoTransports, libp2p.Transport(gater.quicTransport), libp2p.Transport(gater.tcpTransport),
		libp2p.QUICReuse(quicreuse.NewConnManager, quicreuse.OverrideListenUDP(gater.listenQUICUDP)),
		libp2p.Security(noise.ID, noise.New), libp2p.Muxer(yamux.ID, yamux.DefaultTransport),
		libp2p.ListenAddrs(listen...), libp2p.ConnectionGater(gater), libp2p.MultiaddrResolver(gater),
		libp2p.ResourceManager(rm), libp2p.DisableRelay(), libp2p.DisableIdentifyAddressDiscovery(),
		// Suppress AutoNAT v1 probes. Explicit owners install AutoNAT v2, relay
		// serving, guarded circuit routing and signed direct upgrades. Router
		// mapping is installed separately by its explicit session owner.
		// This internal setting is NOT user-visible reachability evidence.
		libp2p.ForceReachabilityPrivate(), libp2p.Ping(false), libp2p.DisableMetrics(),
		libp2p.WithDialTimeout(connectionDialTimeout), libp2p.SwarmOpts(swarm.WithDialRanker(gater.rankAddresses)),
		libp2p.AddrsFactory(func(addrs []ma.Multiaddr) []ma.Multiaddr {
			filtered := make([]ma.Multiaddr, 0, len(addrs))
			for _, a := range addrs {
				if gater.advertiseOwned(a) {
					filtered = append(filtered, a)
				}
			}
			return filtered
		}),
	)
	if err != nil {
		_ = rm.Close()
		return i18n.Errorf("transport.errorLinksHost", err)
	}
	runCtx, cancel := context.WithCancel(ctx)
	gater.tcpListeners.Store(&tcpListenerSource{network: h.Network()})
	r := &serviceScope{ctx: runCtx, localID: h.ID(), h: h, gater: gater,
		requests: make(chan struct{}, maxRequests), found: make(chan peer.AddrInfo, discoveryQueue), peers: make(map[string]Peer), failures: make(chan error, 3), routingWake: make(chan struct{}, 1), seedRoutingWake: make(chan struct{}, 1), policyWake: make(chan struct{}, 1), peerAvailable: s.opts.PeerAvailable}
	var discovery mdns.Service
	defer func() {
		s.mu.Lock()
		s.scope = nil
		r.mu.Lock()
		r.closing = true
		r.mu.Unlock()
		s.mu.Unlock()
		cancel()
		if r.routerMapping != nil {
			// Stop the old peer listeners before potentially slow router deletion.
			// A failed cleanup cannot keep the former Run serving mapped ports.
			_ = h.Network().Close()
			r.routerMapping.stop()
		}
		if r.holePunch != nil {
			r.holePunch.close()
		}
		r.gater.closeIngress()
		if r.exchange != nil {
			r.exchange.close()
		}
		if r.observation != nil {
			r.observation.close()
		}
		if r.relay != nil {
			r.relay.close()
		}
		if r.relayClient != nil {
			r.relayClient.close()
		}
		if r.datagrams != nil {
			_ = r.datagrams.modern.Close()
			_ = r.datagrams.legacy.Close()
		}
		if discovery != nil {
			_ = discovery.Close()
		}
		h.RemoveStreamHandler(deliveryProtocol)
		h.RemoveStreamHandler(hostedProtocol)
		h.RemoveStreamHandler(recordExchangeProtocol)
		h.RemoveStreamHandler(spokenProtocol)
		_ = h.Close()
		if r.relayClient != nil {
			_ = r.relayClient.sdk.Close()
		}
		if r.routerMapping != nil {
			r.routerMapping.close()
		}
		r.wg.Wait()
		_ = rm.Close()
	}()
	h.SetStreamHandler(deliveryProtocol, func(stream network.Stream) {
		if !r.admit() {
			_ = stream.Reset()
			return
		}
		defer r.release()
		s.receive(r, stream)
	})
	if err := s.prepareRecordExchange(r); err != nil {
		return err
	}
	s.prepareHosted(r)
	s.prepareHTTP(r)
	s.prepareMailbox(r)
	s.prepareSpoken(r)
	if err := s.prepareObservation(r); err != nil {
		return err
	}
	if err := s.prepareRelay(r); err != nil {
		return err
	}
	if err := s.prepareRelayClient(r, commonUpgrader); err != nil {
		return err
	}
	if err := s.prepareHolePunch(r); err != nil {
		return err
	}
	s.prepareRouterMapping(r)
	if !s.disableMDNSForTest && gater.ordinaryLANAllowed() {
		serviceName := "_beacon._udp"
		if s.mdnsServiceForTest != "" {
			serviceName = s.mdnsServiceForTest
		}
		discovery = mdns.NewMdnsService(h, serviceName, r)
		if err := discovery.Start(); err != nil {
			return i18n.Errorf("transport.errorLinksMDNS", err)
		}
	}
	if err := s.startDatagrams(r); err != nil {
		return err
	}
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		refresh := time.NewTicker(30 * time.Second)
		defer refresh.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-refresh.C:
				for _, id := range ps.Peers() {
					if id != h.ID() && !peerConnected(h.Network(), id) {
						ps.ClearAddrs(id)
						ps.RemovePeer(id)
					}
				}
				for _, conn := range h.Network().Conns() {
					if runCtx.Err() != nil {
						return
					}
					// Refresh only connected peers, never scan stale addresses.
					_ = s.refreshPeerEvidence(runCtx, r, conn)
				}
			case info := <-r.found:
				_ = s.introduce(runCtx, r, info, false)
			}
		}
	}()
	s.mu.Lock()
	s.scope = r
	s.mu.Unlock()
	s.startPeerPolicy(r)
	s.startRecordRouting(r)
	s.startSeedRouting(r)
	s.startRecordExchange(r)
	if r.relayClient != nil {
		r.relayClient.start()
	}
	if r.holePunch != nil {
		r.holePunch.start()
	}
	if r.routerMapping != nil {
		r.routerMapping.start()
	}
	if r.observation != nil {
		r.observation.start()
	}
	select {
	case <-runCtx.Done():
		return nil
	case err := <-r.failures:
		return err
	}
}

func (r *serviceScope) admit() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closing || r.ctx.Err() != nil {
		return false
	}
	select {
	case r.requests <- struct{}{}:
		r.wg.Add(1)
		return true
	default:
		return false
	}
}
func (r *serviceScope) release() { <-r.requests; r.wg.Done() }

// HandlePeerFound queues untrusted mDNS introductions without dialing. Only
// local direct IPs are retained; the worker authenticates the advertised ID.
func (r *serviceScope) HandlePeerFound(info peer.AddrInfo) {
	if info.ID == r.localID || r.ctx.Err() != nil || !r.gater.ordinaryLANAllowed() {
		return
	}
	filtered := r.localIntroduction(info)
	if len(filtered.Addrs) == 0 {
		return
	}
	select {
	case r.found <- filtered:
	default:
	}
}

func (r *serviceScope) localIntroduction(info peer.AddrInfo) peer.AddrInfo {
	filtered := peer.AddrInfo{ID: info.ID}
	for i, addr := range info.Addrs {
		if i == 64 {
			break
		}
		if r.gater.permits(addr) {
			filtered.Addrs = append(filtered.Addrs, addr)
		}
		if len(filtered.Addrs) == maxAddresses {
			break
		}
	}
	return filtered
}

// introduce authenticates filtered mDNS and explicit user introductions alike.
func (s *Service) introduce(ctx context.Context, r *serviceScope, info peer.AddrInfo, explicit bool) error {
	return s.introduceWithRecord(ctx, r, info, explicit, nil, nil)
}

func (s *Service) introduceWithRecord(ctx context.Context, r *serviceScope, info peer.AddrInfo, explicit bool, wire []byte, receipt *addressbook.DialReservation) error {
	if !r.admit() {
		return ErrBusy
	}
	defer r.release()
	filtered := r.localIntroduction(info)
	if wire != nil || receipt != nil {
		filtered = peer.AddrInfo{ID: info.ID}
		proof := dialProvenance{}
		if wire != nil {
			_, proof, _, _ = recordIntroduction(wire, time.Now())
		} else if receipt != nil {
			if route, err := receipt.SeedAuthority(time.Now()); err == nil {
				proof = seedProvenance(route)
			}
		}
		for _, address := range info.Addrs {
			if r.gater.introducedRoute(proof, address) && len(filtered.Addrs) < maxAddresses {
				filtered.Addrs = append(filtered.Addrs, address)
			}
		}
	}
	if len(filtered.Addrs) == 0 {
		return errLANOnly
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	runCanceled := make(chan struct{})
	stopRun := context.AfterFunc(r.ctx, func() { cancel(); close(runCanceled) })
	defer func() {
		if !stopRun() {
			<-runCanceled
		}
		cancel()
	}()
	ctx, finishIntroduction, err := r.beginIntroduction(ctx, info.ID, explicit)
	if err != nil {
		return err
	}
	defer finishIntroduction()
	source := dialLANDiscovery
	if explicit {
		source = dialExplicit
	}
	if wire != nil {
		source = dialSignedRecord
	} else if receipt != nil {
		source = dialApprovedSeed
	}
	var receipts []*addressbook.DialReservation
	if receipt != nil {
		receipts = append(receipts, receipt)
	}
	revoke, err := r.gater.authorize(ctx, filtered, source, wire, receipts...)
	if err != nil {
		return err
	}
	defer revoke()
	if explicit {
		// The installation peer ID survives restarts but listener ports do not.
		// Retire connections to superseded endpoints before Connect can reuse
		// them. A delayed disconnect must not authenticate the old listener or
		// consume the peer's two connection slots during the replacement dial.
		for _, conn := range r.h.Network().ConnsToPeer(info.ID) {
			current := false
			for _, addr := range filtered.Addrs {
				if conn.RemoteMultiaddr().Equal(addr) {
					current = true
					break
				}
			}
			if !current {
				_ = conn.Close()
			}
		}
		// Replace, rather than append to, cached listener addresses too.
		r.h.Peerstore().ClearAddrs(info.ID)
	}
	// A reciprocal authenticated connection can arrive while the swarm is
	// still dialing a stale address. Stop that dial and use the available
	// connection instead of filling the peer cap or waiting for its timeout.
	dialContext, stopDial := context.WithCancel(ctx)
	connected := &network.NotifyBundle{ConnectedF: func(_ network.Network, conn network.Conn) {
		if conn.RemotePeer() == info.ID {
			stopDial()
		}
	}}
	r.h.Network().Notify(connected)
	connectErr := r.h.Connect(dialContext, filtered)
	r.h.Network().StopNotify(connected)
	stopDial()
	if connectErr != nil && (ctx.Err() != nil || !peerConnected(r.h.Network(), info.ID)) {
		return connectErr
	}
	if err := r.awaitObservationBootstrap(ctx, info.ID); err != nil {
		return err
	}
	stream, err := r.h.NewStream(network.WithNoDial(network.WithAllowLimitedConn(ctx, "introduced relay circuit"), "authenticated peer introduction"), info.ID, deliveryProtocol)
	if err != nil {
		return err
	}
	defer func() { _ = stream.Close() }()
	stop := watchStream(ctx, stream)
	defer stop()
	if err := writeFrame(stream, 0, nil); err != nil {
		return err
	}
	if err := readACK(stream); err != nil {
		return err
	}
	_, err = r.remember(stream.Conn())
	return err
}

// Send has no durable queue. The caller owns retries and event deduplication.
// nil means the recipient's Receive returned nil and its ACK arrived. Errors
// after transmission are ambiguous: the recipient may already have persisted.
func (s *Service) Send(ctx context.Context, recipientNostrHex string, payload []byte) error {
	return s.SendVia(ctx, "", recipientNostrHex, payload)
}

// Refresh only an existing authenticated connection. This does not authorize a
// candidate, dial, spend another destination, or extend its source lease.
func (s *Service) refreshPeerEvidence(ctx context.Context, r *serviceScope, conn network.Conn) error {
	if !r.admit() {
		return ErrBusy
	}
	defer r.release()
	if conn.IsClosed() || !r.gater.permitsRoute(conn.RemoteMultiaddr(), conn.LocalMultiaddr()) {
		return ErrPeerUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	runCanceled := make(chan struct{})
	stopRun := context.AfterFunc(r.ctx, func() { cancel(); close(runCanceled) })
	defer func() {
		if !stopRun() {
			<-runCanceled
		}
		cancel()
	}()
	stream, err := r.openPeerStream(ctx, conn.RemotePeer(), r.gater.connectionFamily(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr()))
	if err != nil {
		return err
	}
	defer func() { _ = stream.Close() }()
	stop := watchStream(ctx, stream)
	defer stop()
	if err := writeFrame(stream, 0, nil); err != nil {
		return err
	}
	if err := readACK(stream); err != nil {
		return err
	}
	_, err = r.remember(stream.Conn())
	return err
}

// SendVia selects an existing authenticated connection from one path family.
// It never dials or substitutes a different family when the requested one is down.
func (s *Service) SendVia(ctx context.Context, family, recipientNostrHex string, payload []byte) error {
	if family != "" && family != "beacon" && family != "internet" {
		return ErrPeerUnavailable
	}
	s.mu.Lock()
	r := s.scope
	if r == nil || r.ctx.Err() != nil {
		s.mu.Unlock()
		return ErrNotRunning
	}
	if len(payload) > MaxPayload {
		s.mu.Unlock()
		return ErrTooLarge
	}
	if !r.admit() {
		s.mu.Unlock()
		return ErrBusy
	}
	s.mu.Unlock()
	defer r.release()
	r.mu.Lock()
	p, ok := r.peers[recipientNostrHex]
	r.mu.Unlock()
	if !ok {
		return ErrPeerUnavailable
	}
	id, err := peer.Decode(p.PeerID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	stopRun := context.AfterFunc(r.ctx, cancel)
	defer stopRun()
	stream, err := r.openPeerStream(ctx, id, family)
	if err != nil {
		return i18n.Join(ErrPeerUnavailable, ctx.Err(), err)
	}
	defer func() { _ = stream.Close() }()
	ctx, cancelPrivate := r.gater.privateOperation(ctx, stream.Conn())
	defer cancelPrivate()
	stop := watchStream(ctx, stream)
	defer stop()
	key, err := transportNostrKey(stream.Conn().RemotePublicKey())
	if err != nil || key != recipientNostrHex || stream.Conn().RemotePeer() != id || !r.gater.privateConnectionAllowed(id, stream.Conn().RemoteMultiaddr(), stream.Conn().LocalMultiaddr()) {
		_ = stream.Reset()
		return ErrPeerUnavailable
	}
	if err := writeFrame(stream, 1, payload); err != nil {
		return err
	}
	if err := readACK(stream); err != nil {
		return err
	}
	if ctx.Err() != nil || !r.gater.privateConnectionAllowed(id, stream.Conn().RemoteMultiaddr(), stream.Conn().LocalMultiaddr()) {
		return ErrPeerUnavailable
	}
	_, err = r.remember(stream.Conn())
	return err
}

func (s *Service) receive(r *serviceScope, stream network.Stream) {
	defer func() { _ = stream.Close() }()
	ctx, cancel := context.WithTimeout(r.ctx, requestTimeout)
	defer cancel()
	ctx, cancelPrivate := r.gater.privateOperation(ctx, stream.Conn())
	defer cancelPrivate()
	stop := watchStream(ctx, stream)
	defer stop()
	sender, err := r.remember(stream.Conn())
	if err != nil {
		_ = stream.Reset()
		return
	}
	var header [5]byte
	if _, err := io.ReadFull(stream, header[:]); err != nil {
		_ = stream.Reset()
		return
	}
	length := binary.BigEndian.Uint32(header[1:])
	if length > MaxPayload || header[0] > 1 || (header[0] == 0 && length != 0) {
		_ = stream.Reset()
		return
	}
	if header[0] == 0 {
		_, _ = stream.Write([]byte{1})
		return
	}
	if !r.gater.privateReceptionAllowed(stream.Conn().RemotePeer(), stream.Conn().RemoteMultiaddr(), stream.Conn().LocalMultiaddr()) {
		_ = stream.Reset()
		return
	}
	if err := stream.Scope().ReserveMemory(int(length), network.ReservationPriorityAlways); err != nil {
		_ = stream.Reset()
		return
	}
	defer stream.Scope().ReleaseMemory(int(length))
	payload := make([]byte, int(length))
	if _, err := io.ReadFull(stream, payload); err != nil {
		_ = stream.Reset()
		return
	}
	if !r.gater.privateReceptionAllowed(stream.Conn().RemotePeer(), stream.Conn().RemoteMultiaddr(), stream.Conn().LocalMultiaddr()) {
		_ = stream.Reset()
		return
	}
	ack := byte(0)
	if (s.opts.Receive != nil || s.opts.ReceiveVia != nil) && ctx.Err() == nil && s.callReceive(ctx, r.gater.connectionFamily(stream.Conn().RemotePeer(), stream.Conn().RemoteMultiaddr(), stream.Conn().LocalMultiaddr()), sender, payload) == nil && ctx.Err() == nil {
		ack = 1
	}
	_, _ = stream.Write([]byte{ack})
}

func (s *Service) callReceive(ctx context.Context, family, sender string, payload []byte) (err error) {
	defer func() {
		if recover() != nil {
			err = ErrRejected
		}
	}()
	if s.opts.ReceiveVia != nil {
		return s.opts.ReceiveVia(ctx, family, sender, payload)
	}
	return s.opts.Receive(ctx, sender, payload)
}

func transportNostrKey(key crypto.PubKey) (string, error) {
	if key == nil || key.Type() != crypto.Secp256k1 {
		return "", i18n.Errorf("transport.errorLinksSecp256k1PeerKeyRequired")
	}
	raw, err := key.Raw()
	if err != nil {
		return "", err
	}
	pub, err := btcec.ParsePubKey(raw)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(schnorr.SerializePubKey(pub)), nil
}

func (r *serviceScope) remember(conn network.Conn) (string, error) {
	if r.gater.controlOnlyPeer(conn.RemotePeer(), conn.RemoteMultiaddr()) {
		return "", ErrDialPolicy
	}
	key, err := transportNostrKey(conn.RemotePublicKey())
	if err != nil {
		return "", err
	}
	if !r.gater.connectionAllowed(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr()) {
		return "", errLANOnly
	}
	id, err := peer.IDFromPublicKey(conn.RemotePublicKey())
	if err != nil || id != conn.RemotePeer() {
		return "", i18n.Errorf("transport.errorLinksPeerIdentityMismatch")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.peers[key]; !exists && len(r.peers) >= r.gater.peerCapacity() {
		for k, p := range r.peers {
			if time.Since(p.LastSeen) > peerFreshness {
				delete(r.peers, k)
			}
		}
		if len(r.peers) >= r.gater.peerCapacity() {
			return "", ErrBusy
		}
	}
	_, known := r.peers[key]
	family := r.gater.connectionFamily(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr())
	evidence := peerFamilyEvidence(family, r.gater.permits(conn.RemoteMultiaddr()))
	value := Peer{PeerID: id.String(), NostrPublicKey: key, DisplayName: id.String(),
		Addresses: []string{conn.RemoteMultiaddr().String()}, LastSeen: time.Now().UTC(), Evidence: evidence, Family: family}
	if r.observed == nil {
		r.observed = make(map[string]Peer)
	}
	if len(r.observed) >= r.gater.connectionCapacity()+maxRequests {
		active := make(map[string]bool)
		for _, current := range r.h.Network().Conns() {
			active[current.ID()] = !current.IsClosed()
		}
		for connection := range r.observed {
			if !active[connection] {
				delete(r.observed, connection)
			}
		}
		if len(r.observed) >= r.gater.connectionCapacity()+maxRequests {
			return "", ErrBusy
		}
	}
	_, observed := r.observed[conn.ID()]
	r.peers[key], r.observed[conn.ID()] = value, value
	r.gater.noteTopologyAnswer(conn, value.LastSeen)
	if !observed {
		select {
		case r.peerAvailable <- key:
		default:
		}
	}
	if !known && r.exchange != nil {
		r.exchange.signal()
	}
	return key, nil
}

func writeFrame(w io.Writer, kind byte, payload []byte) error {
	if len(payload) > MaxPayload {
		return ErrTooLarge
	}
	var header [5]byte
	header[0] = kind
	binary.BigEndian.PutUint32(header[1:], uint32(len(payload))) // #nosec G115 -- len(payload) is bounded to 256 KiB above.
	if _, err := io.Copy(w, bytes.NewReader(header[:])); err != nil {
		return err
	}
	_, err := io.Copy(w, bytes.NewReader(payload))
	return err
}

func readACK(r io.Reader) error {
	var ack [1]byte
	if _, err := io.ReadFull(r, ack[:]); err != nil {
		return err
	}
	if ack[0] != 1 {
		return ErrRejected
	}
	return nil
}

func watchStream(ctx context.Context, stream network.Stream) func() {
	if deadline, ok := ctx.Deadline(); ok {
		_ = stream.SetDeadline(deadline)
	}
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { _ = stream.Reset(); close(done) })
	return func() {
		if !stop() {
			<-done
		}
	}
}
