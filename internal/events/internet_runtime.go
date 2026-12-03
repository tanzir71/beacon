package events

import (
	"context"
	"crypto/sha256"
	"errors"
	"sync"
	"time"

	"github.com/tanzir71/beacon/internal/app/delivery"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/links/policy"
)

// InternetSourceSet supplies reviewed signed introductions and read-only due
// times. Only the guarded transport reserves an actual connection attempt.
type InternetSourceSet interface {
	InternetSeedRoutes(context.Context, time.Time) ([]addressbook.InternetSeedRoute, error)
	InternetRetryAt(context.Context, addressbook.InternetSeedRoute, time.Time) (time.Time, error)
}

// InternetActivity is one invocation-owned source of cached local OS facts.
// Run must honor cancellation; KeepaliveAllowed must do no I/O.
type InternetActivity interface {
	Run(context.Context) error
	KeepaliveAllowed() bool
}

// InternetOptions belongs to Events; it adds no service or default endpoints.
// Unknown idle/battery state suppresses keepalives until its owner supplies it.
type InternetOptions struct {
	Sources          InternetSourceSet
	Transport        *internet.Transport
	KeepaliveAllowed func() bool
	Activity         InternetActivity
}

// InternetStatus is current local capability and connection evidence only.
// It contains no endpoints, identities, retention or recipient-delivery claim.
type InternetStatus struct {
	Supported  bool
	Active     int
	Ready      int
	Reconciled int
	Attempts   uint64
}

type internetWorker struct {
	route    addressbook.InternetSeedRoute
	client   *InternetClient
	cancel   context.CancelFunc
	retiring bool
}

type internetManager struct {
	service             *Service
	options             InternetOptions
	refresh             chan struct{}
	mu                  sync.Mutex // Never held over database, network or join operations.
	ctx                 context.Context
	workers             map[string]*internetWorker
	attempts            uint64
	publishing          sync.Mutex
	returnFallback      map[[32]byte]struct{} // private packet hashes, bounded by the two control queues
	returnHintsDisabled bool
}

func (s *Service) currentDeliveryPolicy() delivery.Policy {
	if s.options.Policy != nil {
		return s.options.Policy()
	}
	return delivery.Policy{Mode: "automatic"}
}

func (s *Service) hasDeliveryPaths() bool {
	if s.options.Deliver != nil || s.options.Paths != nil || s.internet != nil && s.internet.options.Transport.Supported() {
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active != nil && s.active.phones.available.Load()
}

// InternetStatus snapshots capability and the current Events invocation's I/O.
func (s *Service) InternetStatus() InternetStatus {
	m := s.internet
	if m == nil {
		return InternetStatus{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	state := InternetStatus{Supported: m.options.Transport.Supported(), Attempts: m.attempts}
	if m.ctx == nil || m.ctx.Err() != nil {
		return state
	}
	state.Active = len(m.workers) // Includes retiring workers until all I/O joins.
	for _, worker := range m.workers {
		if !worker.retiring && worker.client.Ready() {
			state.Ready++
		}
		if !worker.retiring && worker.client.Reconciled() {
			state.Reconciled++
		}
	}
	return state
}

// RefreshInternet coalesces a configuration/source hint without doing I/O.
func (s *Service) RefreshInternet() {
	if s.internet != nil {
		select {
		case s.internet.refresh <- struct{}{}:
		default:
		}
	}
}

func sameInternetRoute(a, b addressbook.InternetSeedRoute) bool {
	return a.URL == b.URL && a.ListKey == b.ListKey && a.Digest == b.Digest && a.ExpiresAt == b.ExpiresAt
}

func (m *internetManager) run(ctx context.Context) (runErr error) {
	if m.options.Sources == nil || m.options.Transport == nil {
		return ErrUnavailable
	}
	if !m.options.Transport.Supported() {
		<-ctx.Done()
		return nil
	}
	keepalive := m.options.KeepaliveAllowed
	if m.options.Activity != nil {
		if keepalive != nil {
			return ErrUnavailable
		}
		child, cancel := context.WithCancel(ctx)
		ctx = child
		finished := make(chan error, 1)
		go func() {
			var err error
			defer func() {
				if recover() != nil {
					err = ErrUnavailable
				}
				if ctx.Err() == nil || err != nil {
					err = ErrUnavailable
				}
				finished <- err
				cancel()
			}()
			err = m.options.Activity.Run(ctx)
		}()
		defer func() {
			cancel()
			runErr = errors.Join(runErr, <-finished)
		}()
		keepalive = m.options.Activity.KeepaliveAllowed
	}
	if keepalive == nil {
		keepalive = func() bool { return false }
	}
	finished := make(chan *internetWorker, policy.Internet().InternetConnections)
	m.mu.Lock()
	m.ctx, m.workers = ctx, make(map[string]*internetWorker)
	m.returnFallback, m.returnHintsDisabled = make(map[[32]byte]struct{}), false
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		remaining := len(m.workers)
		for _, worker := range m.workers {
			worker.cancel()
		}
		m.mu.Unlock()
		for range remaining {
			<-finished
		}
		m.mu.Lock()
		m.ctx, m.workers = nil, nil
		m.mu.Unlock()
	}()
	var changes <-chan struct{}
	if source, ok := m.options.Sources.(interface{ InternetSeedUpdates() <-chan struct{} }); ok {
		changes = source.InternetSeedUpdates()
	}
	var routes []addressbook.InternetSeedRoute
	cooldown := make(map[string]time.Time)
	var refreshAt, retryAt time.Time
	var previous delivery.Policy
	var cursor int
	fresh := false
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		if ctx.Err() != nil {
			return nil
		}
		now := time.Now()
		current := m.service.currentDeliveryPolicy()
		changed := current != previous
		previous = current
		if changed {
			refreshAt, retryAt = time.Time{}, time.Time{}
		}
		allowed := current.Allows("internet", false)
		if !now.Before(refreshAt) {
			op, cancel := internetOperation(ctx)
			updated, err := m.options.Sources.InternetSeedRoutes(op, now)
			cancel()
			fresh = err == nil && len(updated) <= policy.Internet().RetryTargets
			refreshAt = now.Add(time.Second)
			if fresh {
				routes = routes[:0]
				seen := make(map[string]bool, len(updated))
				for _, route := range updated {
					if seen[route.URL] || route.ExpiresAt <= now.Unix() {
						continue
					}
					seen[route.URL] = true
					routes = append(routes, route)
				}
				for endpoint := range cooldown {
					if !seen[endpoint] {
						delete(cooldown, endpoint)
					}
				}
				refreshAt = now.Add(time.Minute)
				retryAt = time.Time{}
			}
		}
		approved := make(map[string]addressbook.InternetSeedRoute, len(routes))
		for _, route := range routes {
			approved[route.URL] = route
		}
		m.mu.Lock()
		for endpoint, worker := range m.workers {
			route, exists := approved[endpoint]
			if !allowed || changed || worker.route.ExpiresAt <= now.Unix() || fresh && (!exists || !sameInternetRoute(worker.route, route)) {
				worker.retiring = true
				worker.cancel()
			}
		}
		free := policy.Internet().InternetConnections - len(m.workers)
		m.mu.Unlock()
		if allowed && fresh && free > 0 && !now.Before(retryAt) {
			retryAt = now.Add(time.Minute)
			for offset := 0; offset < len(routes) && free > 0; offset++ {
				index := (cursor + offset) % len(routes)
				route := routes[index]
				m.mu.Lock()
				exists := m.workers[route.URL] != nil
				m.mu.Unlock()
				if exists {
					continue
				}
				op, cancel := internetOperation(ctx)
				due, err := m.options.Sources.InternetRetryAt(op, route, now)
				cancel()
				if err != nil {
					retryAt = minInternetTime(retryAt, now.Add(time.Second))
					continue
				}
				due = maxInternetTime(due, cooldown[route.URL])
				if now.Before(due) {
					retryAt = minInternetTime(retryAt, due)
					continue
				}
				child, cancel := context.WithCancel(ctx)
				worker := &internetWorker{route: route, cancel: cancel, client: NewInternetClient(InternetClientOptions{Identity: m.service.options.Identity, Transport: m.options.Transport, History: m.service, KeepaliveAllowed: keepalive})}
				m.mu.Lock()
				m.workers[route.URL] = worker
				m.attempts++
				m.mu.Unlock()
				go func() {
					defer func() { _ = recover(); finished <- worker }()
					_ = worker.client.Run(child, route)
				}()
				free--
			}
			if len(routes) > 0 {
				cursor = (cursor + 1) % len(routes)
			}
		}
		// One bounded policy fallback timer; no probe or network traffic.
		delay := time.Second
		for _, next := range []time.Time{refreshAt, retryAt} {
			if next.After(now) && next.Sub(now) < delay {
				delay = next.Sub(now)
			}
		}
		timer.Reset(delay)
		select {
		case <-ctx.Done():
			return nil
		case worker := <-finished:
			worker.cancel()
			m.mu.Lock()
			if m.workers[worker.route.URL] == worker {
				delete(m.workers, worker.route.URL)
			}
			m.mu.Unlock()
			if _, exists := approved[worker.route.URL]; exists {
				cooldown[worker.route.URL] = time.Now().Add(time.Second)
			}
			refreshAt, retryAt = time.Time{}, time.Time{}
		case <-m.refresh:
			refreshAt, retryAt = time.Time{}, time.Time{}
		case _, ok := <-changes:
			if !ok {
				changes = nil
			}
			refreshAt, retryAt = time.Time{}, time.Time{}
		case <-timer.C:
		}
	}
}

func minInternetTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}
func maxInternetTime(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// publish offers originals to every ready approved source. Returns first use
// their authenticated parent sources; absent/failed hints retain fan-out.
// Public OK is acceptance only, never recipient acknowledgement.
func (m *internetManager) publish(ctx context.Context, recipient string, packet []byte) (DeliveryResult, error) {
	if !m.publishing.TryLock() {
		return DeliveryResult{}, ErrNoPath
	}
	defer m.publishing.Unlock()
	if !m.service.currentDeliveryPolicy().Allows("internet", false) {
		return DeliveryResult{}, ErrNoPath
	}
	m.mu.Lock()
	clients := make([]*InternetClient, 0, len(m.workers))
	preferred := make([]*InternetClient, 0, len(m.workers))
	sources, hinted := ctx.Value(internetReturnSourcesKey{}).([]string)
	var key [32]byte
	if hinted {
		key = sha256.Sum256(packet)
	}
	_, failed := m.returnFallback[key]
	if m.ctx != nil && m.ctx.Err() == nil {
		for _, worker := range m.workers {
			if !worker.retiring && worker.client.Ready() {
				clients = append(clients, worker.client)
				if hinted && !failed && !m.returnHintsDisabled {
					for _, source := range sources {
						if source == worker.route.URL {
							preferred = append(preferred, worker.client)
							break
						}
					}
				}
			}
		}
	}
	m.mu.Unlock()
	if len(clients) == 0 {
		return DeliveryResult{}, ErrNoPath
	}
	if len(preferred) == 0 || len(preferred) == len(clients) {
		return m.publishClients(ctx, clients, recipient, packet)
	}
	value, err := m.publishClients(ctx, preferred, recipient, packet)
	m.mu.Lock()
	if value.Accepted {
		delete(m.returnFallback, key)
	} else if len(m.returnFallback) < 2*MaxQueued {
		m.returnFallback[key] = struct{}{}
	} else {
		// Exhausted optimization metadata falls back to ordinary behavior.
		m.returnHintsDisabled = true
	}
	m.mu.Unlock()
	if value.Accepted || ctx.Err() != nil {
		return value, err
	}
	remaining := make([]*InternetClient, 0, len(clients)-len(preferred))
	for _, client := range clients {
		found := false
		for _, candidate := range preferred {
			found = found || candidate == client
		}
		if !found {
			remaining = append(remaining, client)
		}
	}
	return m.publishClients(ctx, remaining, recipient, packet)
}

func (m *internetManager) publishClients(ctx context.Context, clients []*InternetClient, recipient string, packet []byte) (DeliveryResult, error) {
	type result struct {
		value DeliveryResult
		err   error
	}
	results := make(chan result, len(clients))
	for _, client := range clients {
		packetCopy := append([]byte(nil), packet...)
		go func() {
			var r result
			defer func() {
				if recover() != nil {
					r.err = ErrUnavailable
				}
				results <- r
			}()
			r.value, r.err = client.Publish(ctx, recipient, packetCopy)
		}()
	}
	accepted := false
	var invalid error
	for range clients {
		r := <-results
		accepted = accepted || r.value.Accepted
		if errors.Is(r.err, ErrDeliveryPaths) {
			invalid = r.err
		}
	}
	if accepted {
		return DeliveryResult{Accepted: true, internetAccepted: true}, nil
	}
	if invalid != nil {
		return DeliveryResult{}, invalid
	}
	return DeliveryResult{}, ErrNoPath
}
