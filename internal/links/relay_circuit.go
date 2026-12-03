package links

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/transport"
	ma "github.com/multiformats/go-multiaddr"
	manet "github.com/multiformats/go-multiaddr/net"
)

type circuitTransport struct {
	transport.Transport
	owner *relayClientScope
}

func (*circuitTransport) SkipResolve(context.Context, ma.Multiaddr) bool { return true }

func (t *circuitTransport) CanDial(address ma.Multiaddr) bool {
	return t.owner.source(address, false) != nil
}

func (t *circuitTransport) Dial(ctx context.Context, address ma.Multiaddr, id peer.ID) (transport.CapableConn, error) {
	g := t.owner.r.gater
	source := t.owner.source(address, false)
	if source == nil {
		return nil, ErrNoIntroduction
	}
	lease, err := g.authorization(id, address)
	if err != nil || lease.receipt == nil {
		return nil, ErrNoIntroduction
	}
	finish, err := g.beginDial(ctx, id)
	if err != nil {
		return nil, err
	}
	defer finish()
	if current, err := g.authorization(id, address); err != nil || current != lease {
		return nil, ErrNoIntroduction
	}
	if err := g.reserveDial(ctx, address, lease.proof); err != nil {
		return nil, err
	}
	// The physical relay socket already owns its WAN admission. The durable
	// destination receipt grants one logical circuit, never a new relay dial.
	ctxSource, cancel, err := lease.receipt.AuthorizeAddressFor(ctx, t.owner.r.ctx, address.String(), g.sourceNow())
	if err != nil {
		return nil, err
	}
	session, err := t.owner.newCircuit(source, ctxSource, cancel)
	if err != nil {
		return nil, err
	}
	session.id, session.proof = id, lease.proof
	session.topologyAddress = address
	session.mailboxPeer.Store(lease.proof.Mailbox)
	op, cancelOp := context.WithCancel(ctx)
	stop := context.AfterFunc(session.ctx, cancelOp)
	defer func() { stop(); cancelOp() }()
	op = context.WithValue(op, relayHopKey{}, source)
	op = context.WithValue(op, circuitDialKey{}, session)
	session.operation = op
	g.mu.Lock()
	delete(lease.addresses, address.String())
	if lease.proof.Source == dialSignedRecord {
		g.sourceCounts.SignedRecord++
	} else {
		g.sourceCounts.ApprovedSeed++
	}
	g.mu.Unlock()
	conn, err := t.Transport.Dial(op, address, id)
	if err != nil {
		if conn != nil {
			_ = conn.Close()
		}
		session.release()
		return nil, err
	}
	if session.hop == nil || session.ctx.Err() != nil {
		_ = conn.Close()
		session.release()
		return nil, ErrNoIntroduction
	}
	session.hop.detachOperation()
	session.finishStartup()
	return bindSourceConnection(session.ctx, conn, session.cancel, session.release)
}

type circuitSession struct {
	owner           *relayClientScope
	source          *relaySource
	ctx             context.Context
	cancel          context.CancelFunc
	stop            func() bool
	stopPeer        atomic.Pointer[circuitWatch]
	timer           *time.Timer
	startup         func()
	startOne        sync.Once
	once            sync.Once
	id              peer.ID
	address         ma.Multiaddr
	topologyAddress ma.Multiaddr
	proof           dialProvenance
	incoming        bool
	hop             *relayClientStream
	operation       context.Context
	secured         atomic.Bool
	mailboxPeer     atomic.Bool
}

type circuitWatch struct{ stop func() bool }

// Before secured identity, an incoming reservation admits only the bounded
// Noise handshake. secure binds an allowed destination/source before app data.
func (s *circuitSession) policyAllowed() bool {
	g := s.owner.r.gater
	if s.incoming && !s.secured.Load() {
		return g.ordinaryWANAllowed() || g.mailboxAllowed() || g.ordinaryLANAllowed() && g.relayBeaconPath(s.source)
	}
	return s.ordinaryAllowed() || g.mailboxAllowed() && (s.mailboxPeer.Load() || s.incoming && g.publicMailbox())
}

func (s *relayClientScope) newCircuit(source *relaySource, parent context.Context, cancelParent context.CancelFunc) (*circuitSession, error) {
	finish, ok := s.r.gater.traffic.BeginHandshake()
	if !ok {
		cancelParent()
		return nil, ErrBusy
	}
	ctx, cancel := context.WithCancel(parent)
	session := &circuitSession{owner: s, source: source, ctx: ctx, startup: finish}
	session.stop = context.AfterFunc(source.ctx, cancel)
	session.cancel = func() { cancel(); cancelParent() }
	session.timer = time.AfterFunc(requestTimeout, cancel)
	return session, nil
}

func (s *circuitSession) finishStartup() {
	s.startOne.Do(func() { s.timer.Stop(); s.startup() })
}

func (s *circuitSession) release() {
	s.once.Do(func() {
		s.cancel()
		s.stop()
		if watch := s.stopPeer.Load(); watch != nil {
			watch.stop()
		}
		s.finishStartup()
		s.owner.mu.Lock()
		delete(s.owner.circuits, s)
		s.owner.mu.Unlock()
	})
}

// The original raw connection reaches the standard Noise connection gater.
// Its unexported hook binds the authenticated end peer, not a relay assertion.
func (s *circuitSession) secure(direction network.Direction, id peer.ID, address ma.Multiaddr) bool {
	if s.ctx.Err() != nil || !s.source.allowed() || !s.owner.r.gater.permitsRoute(address) {
		return false
	}
	if direction == network.DirOutbound {
		if s.incoming || s.id != id || !s.owner.r.gater.introducedRoute(s.proof, address) {
			return false
		}
	} else {
		if !s.incoming {
			return false
		}
		g := s.owner.r.gater
		g.mu.Lock()
		incoming := g.incoming[id]
		g.mu.Unlock()
		var parent context.Context
		if incoming != nil && incoming.ctx.Err() == nil {
			proof := dialProvenance{Source: dialSignedRecord, RecordID: incoming.recordID, PublicKey: incoming.public, PeerID: incoming.id.String(), Mailbox: incoming.mailbox, Relay: incoming.relay}
			topology := s.incomingTopology(incoming)
			if incoming.personal && (g.incomingChoice == nil || g.incomingChoice(incoming.public)) && g.circuitOrdinaryAllowed(proof, topology, s.source) || g.mailboxAllowed() && incoming.mailbox {
				parent = incoming.ctx
				s.proof, s.topologyAddress = proof, topology
			}
		}
		if parent == nil && (g.ordinaryWANAllowed() && g.publicLighthouse() || g.mailboxAllowed() && g.publicMailbox()) {
			parent = g.publicContext
		}
		if parent == nil || parent.Err() != nil {
			return false
		}
		s.id = id
		s.mailboxPeer.Store(s.proof.Mailbox)
		watch := &circuitWatch{stop: context.AfterFunc(parent, s.cancel)}
		s.stopPeer.Store(watch)
		if s.ctx.Err() != nil {
			watch.stop()
			return false
		}
	}
	s.secured.Store(true)
	s.address = address
	if !s.policyAllowed() {
		return false
	}
	s.owner.mu.Lock()
	defer s.owner.mu.Unlock()
	if s.owner.closed || s.ctx.Err() != nil || len(s.owner.circuits) >= s.owner.r.gater.connectionCapacity() {
		return false
	}
	for other := range s.owner.circuits {
		if other != s && other.id == id && other.address.Equal(address) {
			return false
		}
	}
	s.owner.circuits[s] = struct{}{}
	return true
}

func (s *relayClientScope) circuit(id peer.ID, address ma.Multiaddr) *circuitSession {
	s.mu.Lock()
	defer s.mu.Unlock()
	for session := range s.circuits {
		if session.id == id && session.address.Equal(address) && session.ctx.Err() == nil && session.policyAllowed() && session.source.allowed() {
			return session
		}
	}
	return nil
}

type circuitUpgrader struct {
	transport.Upgrader
	owner *relayClientScope
}

func (u *circuitUpgrader) Upgrade(ctx context.Context, t transport.Transport, raw manet.Conn, direction network.Direction, id peer.ID, scope network.ConnManagementScope) (transport.CapableConn, error) {
	session, ok := ctx.Value(circuitDialKey{}).(*circuitSession)
	if !ok || direction != network.DirOutbound || session.id != id {
		_ = raw.Close()
		return nil, ErrNoIntroduction
	}
	wrapped := newCircuitRaw(raw, session)
	return u.Upgrader.Upgrade(ctx, t, wrapped, direction, id, scope)
}

func (u *circuitUpgrader) GateMaListener(listener manet.Listener) transport.GatedMaListener {
	return u.Upgrader.GateMaListener(&circuitRawListener{Listener: listener, owner: u.owner})
}

func (u *circuitUpgrader) UpgradeListener(t transport.Transport, listener manet.Listener) transport.Listener {
	return u.UpgradeGatedMaListener(t, u.GateMaListener(listener))
}

func (u *circuitUpgrader) UpgradeGatedMaListener(t transport.Transport, listener transport.GatedMaListener) transport.Listener {
	return &circuitListener{Listener: u.Upgrader.UpgradeGatedMaListener(t, listener), owner: u.owner}
}

type circuitRawListener struct {
	manet.Listener
	owner *relayClientScope
}

func (l *circuitRawListener) Accept() (manet.Conn, error) {
	for {
		raw, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		source := l.owner.source(raw.RemoteMultiaddr(), true)
		if source == nil {
			_ = raw.Close()
			continue
		}
		l.owner.mu.Lock()
		reservation := l.owner.reservation
		l.owner.mu.Unlock()
		if reservation == nil || reservation.source != source || reservation.ctx.Err() != nil {
			_ = raw.Close()
			continue
		}
		session, err := l.owner.newCircuit(source, reservation.ctx, func() {})
		if err != nil {
			_ = raw.Close()
			continue
		}
		session.incoming = true
		return newCircuitRaw(raw, session), nil
	}
}

type circuitRaw struct {
	manet.Conn
	session *circuitSession
	stop    func() bool
	once    sync.Once
	err     error
}

func newCircuitRaw(conn manet.Conn, session *circuitSession) *circuitRaw {
	wrapped := &circuitRaw{Conn: conn, session: session}
	wrapped.stop = context.AfterFunc(session.ctx, wrapped.retire)
	return wrapped
}

func (c *circuitRaw) allowCircuitPeer(direction network.Direction, id peer.ID) bool {
	return c.session.secure(direction, id, c.RemoteMultiaddr())
}
func (c *circuitRaw) allowCircuitAccept() bool {
	return c.session.incoming && c.session.ctx.Err() == nil && c.session.owner.source(c.RemoteMultiaddr(), true) == c.session.source
}
func (c *circuitRaw) Close() error {
	c.stop()
	c.retire()
	return c.err
}
func (c *circuitRaw) retire() {
	c.once.Do(func() {
		c.err = c.Conn.Close()
		c.session.release()
	})
}
func (c *circuitRaw) Stat() network.ConnStats {
	if conn, ok := c.Conn.(network.ConnStat); ok {
		return conn.Stat()
	}
	return network.ConnStats{}
}
func (c *circuitRaw) allowed() bool {
	return c.session.owner.allowed() && c.session.policyAllowed() && c.session.ctx.Err() == nil && c.session.source.allowed()
}
func (c *circuitRaw) Read(data []byte) (int, error) {
	if !c.allowed() {
		return 0, ErrNoIntroduction
	}
	n, err := c.Conn.Read(data)
	if !c.allowed() {
		c.session.cancel()
		return 0, ErrDialPolicy
	}
	return n, err
}
func (c *circuitRaw) Write(data []byte) (int, error) {
	if !c.allowed() {
		return 0, ErrNoIntroduction
	}
	n, err := c.Conn.Write(data)
	if !c.allowed() {
		c.session.cancel()
		return n, ErrDialPolicy
	}
	return n, err
}

type circuitListener struct {
	transport.Listener
	owner *relayClientScope
}

func (l *circuitListener) Accept() (transport.CapableConn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		session := l.owner.circuit(conn.RemotePeer(), conn.RemoteMultiaddr())
		if session == nil || !session.incoming {
			_ = conn.Close()
			continue
		}
		session.finishStartup()
		return bindSourceConnection(session.ctx, conn, session.cancel, session.release)
	}
}
