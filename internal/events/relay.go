package events

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"iter"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/eventstore"
	"fiatjaf.com/nostr/khatru"
	"github.com/tanzir71/beacon/internal/i18n"
)

const maxRelayConnections = 8
const maxRelayFilters = 8

type relayRuntime struct {
	relay       *khatru.Relay
	mu          sync.Mutex
	closing     bool
	connections map[*relayConn]struct{}
	slots       chan struct{}
	broadcast   chan nostr.Event
	done        chan struct{}
}

type relayLease struct {
	mu      sync.Mutex
	filters int
}

type relayLeaseKey struct{}

// RelayHandler is stable across service restarts. The parent mounts it on its
// common HTTP server; neither this handler nor Run opens a listener.
// Only loopback clients using a local Host and absent or same Origin may enter.
func (s *Service) RelayHandler() http.Handler { return http.HandlerFunc(s.serveRelay) }

func (s *Service) serveRelay(w http.ResponseWriter, r *http.Request) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	ip, parseErr := netip.ParseAddr(host)
	if err != nil || parseErr != nil || !ip.Unmap().IsLoopback() || !localRelayHost(r.Host) {
		http.Error(w, i18n.Text(i18n.Select(r), "message.httpLocalOnly"), http.StatusForbidden)
		return
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || !strings.EqualFold(u.Host, r.Host) || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
			http.Error(w, i18n.Text(i18n.Select(r), "message.httpSameOrigin"), http.StatusForbidden)
			return
		}
	}
	if r.Method != http.MethodGet || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		http.Error(w, i18n.Text(i18n.Select(r), "message.httpGetOnly"), http.StatusForbidden)
		return
	}
	a, ctx, release, err := s.acquire(r.Context())
	if err != nil {
		http.Error(w, i18n.ErrorText(i18n.Select(r), err), http.StatusServiceUnavailable)
		return
	}
	defer release()
	state := a.relay
	select {
	case state.slots <- struct{}{}:
	default:
		http.Error(w, i18n.ErrorText(i18n.Select(r), ErrBusy), http.StatusTooManyRequests)
		return
	}
	var once sync.Once
	releaseSlot := func() { once.Do(func() { <-state.slots }) }
	tracked := &relayResponse{ResponseWriter: w, state: state, release: releaseSlot}
	defer func() {
		if !tracked.hijacked {
			releaseSlot()
		}
	}()
	ctx = context.WithValue(ctx, relayLeaseKey{}, &relayLease{})
	state.relay.ServeHTTP(tracked, r.WithContext(ctx))
}

func localRelayHost(host string) bool {
	u, err := url.Parse("http://" + host)
	if err != nil || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.Host != host {
		return false
	}
	if strings.EqualFold(u.Hostname(), "localhost") {
		return true
	}
	ip, err := netip.ParseAddr(u.Hostname())
	return err == nil && ip.Unmap().IsLoopback()
}

// The response adapter tracks hijacked sockets without replacing khatru's
// WebSocket protocol. Closing a Run closes even upgraded HTTP connections.
type relayResponse struct {
	http.ResponseWriter
	state    *relayRuntime
	release  func()
	hijacked bool
}

func (w *relayResponse) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, i18n.Errorf("message.errorWebsocketUpgradesAreUnavailable")
	}
	conn, buffered, err := h.Hijack()
	if err != nil {
		return nil, nil, err
	}
	w.hijacked = true
	tracked := &relayConn{Conn: conn, state: w.state, release: w.release}
	w.state.mu.Lock()
	if w.state.closing {
		w.state.mu.Unlock()
		_ = tracked.Close()
		return nil, nil, ErrUnavailable
	}
	w.state.connections[tracked] = struct{}{}
	w.state.mu.Unlock()
	return tracked, buffered, nil
}

type relayConn struct {
	net.Conn
	state   *relayRuntime
	release func()
	once    sync.Once
}

func (c *relayConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(func() {
		c.state.mu.Lock()
		delete(c.state.connections, c)
		c.state.mu.Unlock()
		c.release()
	})
	return err
}

func (r *relayRuntime) close() {
	r.mu.Lock()
	r.closing = true
	connections := make([]*relayConn, 0, len(r.connections))
	for conn := range r.connections {
		connections = append(connections, conn)
	}
	r.mu.Unlock()
	for _, conn := range connections {
		_ = conn.Close()
	}
	r.relay.DisconnectAll()
	<-r.done
}

func (s *Service) newRelay(a *invocation) *relayRuntime {
	r := &relayRuntime{relay: khatru.NewRelay(), connections: make(map[*relayConn]struct{}), slots: make(chan struct{}, maxRelayConnections), broadcast: make(chan nostr.Event, 32), done: make(chan struct{})}
	store := &relayStore{service: s, active: a}
	r.relay.Log = log.New(io.Discard, "", 0)
	r.relay.MaxMessageSize = MaxPayloadBytes + 1024
	r.relay.WriteWait = 2 * time.Second
	r.relay.PongWait = 30 * time.Second
	r.relay.PingPeriod = 20 * time.Second
	r.relay.Info.Name = i18n.Text("en", "message.protocolName")
	r.relay.Info.SupportedNIPs = []any{1, 11, 17, 59}
	r.relay.OnEvent = func(_ context.Context, event nostr.Event) (bool, string) {
		payload, err := json.Marshal(event)
		if err != nil || len(payload) > MaxPayloadBytes || !s.validOuter(event, true) {
			return true, i18n.Text("en", "message.protocolSignedOnly")
		}
		return false, ""
	}
	r.relay.StoreEvent = func(ctx context.Context, event nostr.Event) error { return store.save(ctx, event) }
	r.relay.QueryStored = func(ctx context.Context, filter nostr.Filter) iter.Seq[nostr.Event] {
		return store.query(ctx, filter, QueryLimit)
	}
	r.relay.OnRequest = func(ctx context.Context, filter nostr.Filter) (bool, string) {
		if err := s.validateRelayFilter(filter); err != nil {
			return true, err.Error()
		}
		conn := khatru.GetConnection(ctx)
		if conn == nil {
			return true, i18n.Text("en", "message.protocolLocalConnection")
		}
		lease, _ := conn.Request.Context().Value(relayLeaseKey{}).(*relayLease)
		if lease == nil {
			return true, i18n.Text("en", "message.protocolLocalConnection")
		}
		lease.mu.Lock()
		defer lease.mu.Unlock()
		// A lifetime budget also covers concurrently arriving REQs/multi-filters;
		// it cannot race the SDK's later subscription registration.
		if lease.filters >= maxRelayFilters {
			return true, i18n.Text("en", "message.protocolQueryQuota")
		}
		lease.filters++
		return false, ""
	}
	go func() {
		defer close(r.done)
		for {
			select {
			case <-a.ctx.Done():
				return
			case event := <-r.broadcast:
				r.relay.BroadcastEvent(event)
			}
		}
	}()
	return r
}

func (s *Service) validOuter(event nostr.Event, toUs bool) bool {
	return s.validOuterWith(event, toUs, func(event nostr.Event) bool { return event.VerifySignature() })
}

func (s *Service) validOuterWith(event nostr.Event, toUs bool, signature func(nostr.Event) bool) bool {
	return event.Kind == nostr.KindGiftWrap && event.ID == event.GetID() && signature(event) && (!toUs || hasRecipient(event.Tags, s.options.Identity.NostrPublicKey()))
}

func (s *Service) validateRelayFilter(f nostr.Filter) error {
	if len(f.IDs) > QueryLimit || len(f.Authors) > 32 || len(f.Kinds) > 1 || (len(f.Kinds) == 1 && f.Kinds[0] != nostr.KindGiftWrap) || f.Search != "" || f.Limit < 0 || f.Limit > QueryLimit || len(f.Tags) > 1 {
		return i18n.Errorf("message.errorInvalidQueryOnlyBoundedRecipientGiftWraps")
	}
	for key, values := range f.Tags {
		if key != "p" || len(values) != 1 || values[0] != s.options.Identity.NostrPublicKey().Hex() {
			return i18n.Errorf("message.errorInvalidQueryOnlyThisInstallationSRecipient")
		}
	}
	return nil
}

// relayStore implements the SDK store interface over the service-owned SQLite
// connection. Explicit hooks preserve request cancellation without starting
// UseEventstore's unrelated expiration-manager goroutine.
type relayStore struct {
	service *Service
	active  *invocation
}

var _ eventstore.Store = (*relayStore)(nil)

func (r *relayStore) Init() error { return nil }
func (r *relayStore) Close()      {} // Run exclusively owns and closes the database.
func (r *relayStore) DeleteEvent(nostr.ID) error {
	return i18n.Errorf("message.errorBlockedDeletionIsNotEnabledOnThisRecipientRelay")
}
func (r *relayStore) ReplaceEvent(nostr.Event) ([]nostr.Event, error) {
	return nil, i18n.Errorf("message.errorBlockedReplaceableEventsAreNotAccepted")
}
func (r *relayStore) SaveEvent(event nostr.Event) error { return r.save(r.active.ctx, event) }
func (r *relayStore) save(ctx context.Context, event nostr.Event) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	inserted, err := r.service.receiveWrapped(ctx, nil, payload, r.active)
	if err == nil && !inserted {
		return eventstore.ErrDupEvent
	}
	return err
}
func (r *relayStore) QueryEvents(f nostr.Filter, maxLimit int) iter.Seq[nostr.Event] {
	return r.query(r.active.ctx, f, maxLimit)
}
func (r *relayStore) CountEvents(f nostr.Filter) (uint32, error) {
	if err := r.service.validateRelayFilter(f); err != nil {
		return 0, err
	}
	var count uint32
	f.Limit = 0
	f.LimitZero = false
	for range r.QueryEvents(f, MaxMessages) {
		count++
	}
	return count, nil
}

func (r *relayStore) query(ctx context.Context, f nostr.Filter, maxLimit int) iter.Seq[nostr.Event] {
	return func(yield func(nostr.Event) bool) {
		if r.service.validateRelayFilter(f) != nil || f.LimitZero || maxLimit <= 0 {
			return
		}
		a, ctx, release, err := r.service.acquireFor(ctx, r.active)
		if err != nil {
			return
		}
		defer release()
		limit := min(maxLimit, MaxMessages)
		if f.Limit > 0 {
			limit = min(limit, f.Limit)
		}
		// SQLite sorts the bounded store, not a plaintext or unbounded Go slice.
		rows, err := a.db.QueryContext(ctx, `SELECT payload FROM giftwraps WHERE recipient=?
			ORDER BY created DESC,id DESC LIMIT ?`, r.service.options.Identity.NostrPublicKey().Hex(), MaxMessages)
		if err != nil {
			return
		}
		defer func() { _ = rows.Close() }()
		count := 0
		for rows.Next() {
			var payload []byte
			if rows.Scan(&payload) != nil || len(payload) > MaxPayloadBytes {
				return
			}
			var event nostr.Event
			if json.Unmarshal(payload, &event) != nil || event.Kind != nostr.KindGiftWrap || !hasRecipient(event.Tags, r.service.options.Identity.NostrPublicKey()) {
				return
			}
			if f.Matches(event) {
				if !r.service.validOuter(event, true) {
					return
				}
				if !yield(event) {
					return
				}
				count++
				if count >= limit {
					return
				}
			}
		}
	}
}

// WrappedEvents exports only the newest QueryLimit serialized NIP-59 gift wraps
// for bounded forwarding queries, including pending outgoing ciphertext. It
// never exports the locally decrypted message record or a key. Complete offline
// queue export uses OfflineEvents, which also includes pending control returns.
func (s *Service) WrappedEvents(ctx context.Context) ([][]byte, error) {
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	rows, err := a.db.QueryContext(ctx, "SELECT payload FROM giftwraps ORDER BY created DESC,id DESC LIMIT ?", QueryLimit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	result := make([][]byte, 0)
	for rows.Next() {
		var payload []byte
		if err := rows.Scan(&payload); err != nil {
			return nil, err
		}
		var event nostr.Event
		if len(payload) > MaxPayloadBytes || json.Unmarshal(payload, &event) != nil || !s.validOuter(event, false) {
			return nil, i18n.Errorf("message.errorExportWrappedEvents", ErrStore)
		}
		result = append(result, payload)
	}
	return result, rows.Err()
}
