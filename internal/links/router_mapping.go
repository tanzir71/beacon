package links

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/links/router"
)

type routerMappingKey struct {
	protocol string
	port     uint16
}

type routerMappingScope struct {
	s               *Service
	r               *serviceScope
	grant           router.Grant
	ctx             context.Context
	cancel          context.CancelFunc
	stopGrant       func() bool
	started         atomic.Bool
	done            chan struct{}
	wake            chan struct{}
	mu              sync.Mutex
	device          router.Gateway
	leases          map[routerMappingKey]router.Lease
	state           string
	next            time.Time
	operationCancel context.CancelFunc
	closeOnce       sync.Once
}

func (s *Service) prepareRouterMapping(r *serviceScope) {
	if s.opts.RouterMapping == nil {
		return
	}
	grant := s.opts.RouterMapping.Capture()
	if !grant.Enabled() {
		return
	}
	ctx, cancel := context.WithCancel(r.ctx)
	owner := &routerMappingScope{s: s, r: r, grant: grant, ctx: ctx, cancel: cancel, done: make(chan struct{}), wake: make(chan struct{}, 1), leases: make(map[routerMappingKey]router.Lease), state: "starting"}
	owner.stopGrant = context.AfterFunc(grant.Context, cancel)
	r.routerMapping = owner
}

func (m *routerMappingScope) allowed() bool {
	return m.ctx.Err() == nil && m.grant.Enabled() && m.s.opts.AllowWAN != nil && m.s.opts.AllowWAN()
}
func (m *routerMappingScope) signal() {
	m.mu.Lock()
	m.next = time.Time{}
	cancel := m.operationCancel
	m.mu.Unlock()
	if !m.allowed() && cancel != nil {
		cancel()
	}
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// Policy changes cancel new/renewing work without canceling the independent,
// bounded deletion calls needed to withdraw this owner's entries.
func (m *routerMappingScope) operation(limit time.Duration) (context.Context, func()) {
	op, cancel := context.WithTimeout(m.ctx, limit)
	m.mu.Lock()
	m.operationCancel = cancel
	m.mu.Unlock()
	if !m.allowed() {
		cancel()
	}
	return op, func() {
		cancel()
		m.mu.Lock()
		m.operationCancel = nil
		m.mu.Unlock()
	}
}

func (m *routerMappingScope) ports() []routerMappingKey {
	m.mu.Lock()
	device := m.device
	m.mu.Unlock()
	if device == nil {
		return nil
	}
	var ports []routerMappingKey
	seen := make(map[routerMappingKey]bool)
	for _, address := range m.r.h.Network().ListenAddresses() {
		endpoint, protocol, valid := policy.DirectEndpoint(address)
		if !valid || !endpoint.Addr().Is4() || endpoint.Addr() != device.LocalIP() {
			continue
		}
		kind := "tcp"
		if protocol == ma.P_QUIC_V1 {
			kind = "udp"
		}
		key := routerMappingKey{kind, endpoint.Port()}
		if !seen[key] {
			seen[key] = true
			ports = append(ports, key)
		}
	}
	sort.Slice(ports, func(i, j int) bool {
		if ports[i].protocol != ports[j].protocol {
			return ports[i].protocol < ports[j].protocol
		}
		return ports[i].port < ports[j].port
	})
	if len(ports) > router.MaxMappings {
		ports = ports[:router.MaxMappings]
	}
	return ports
}

func (m *routerMappingScope) start() {
	m.started.Store(true)
	m.r.wg.Add(1)
	go func() {
		defer m.r.wg.Done()
		defer close(m.done)
		defer func() {
			if recover() != nil && m.r.ctx.Err() == nil {
				select {
				case m.r.failures <- i18n.Errorf("router.errorWorker"):
				default:
				}
			}
		}()
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		m.refresh(time.Now())
		for {
			select {
			case <-m.ctx.Done():
				return
			case <-tick.C:
				m.refresh(time.Now())
			case <-m.wake:
				m.refresh(time.Now())
			}
		}
	}()
}

func (m *routerMappingScope) refresh(now time.Time) {
	if m.ctx.Err() != nil {
		return
	}
	if !m.allowed() {
		m.mu.Lock()
		due := m.state != "paused" || !now.Before(m.next)
		m.mu.Unlock()
		if !due {
			return
		}
		m.removeAll()
		m.mu.Lock()
		m.state = "paused"
		m.next = time.Now().Add(router.LeaseDuration / 3)
		m.mu.Unlock()
		return
	}
	m.mu.Lock()
	device, next := m.device, m.next
	if m.state == "paused" {
		next = time.Time{}
	}
	m.mu.Unlock()
	if now.Before(next) {
		return
	}
	if device == nil {
		m.mu.Lock()
		m.state = "searching"
		m.mu.Unlock()
		factory := m.s.opts.RouterFactory
		if factory == nil {
			factory = router.Discover
		}
		op, cancel := m.operation(router.DiscoveryTimeout)
		found, err := factory(op, m.grant, m.r.h.Network().ListenAddresses(), m.s.opts.Connections)
		cancel()
		if err != nil || found == nil || !m.allowed() {
			if found != nil {
				_ = found.Close()
			}
			m.mu.Lock()
			m.state = "unavailable"
			m.next = time.Now().Add(5 * time.Minute)
			m.mu.Unlock()
			return
		}
		m.mu.Lock()
		m.device = found
		m.mu.Unlock()
		device = found
	}
	ports := m.ports()
	wanted := make(map[routerMappingKey]bool, len(ports))
	for _, key := range ports {
		wanted[key] = true
	}
	m.mu.Lock()
	old := make(map[routerMappingKey]router.Lease, len(m.leases))
	for key, lease := range m.leases {
		old[key] = lease
	}
	m.mu.Unlock()
	for key, lease := range old {
		if !wanted[key] {
			op, cancel := context.WithTimeout(context.Background(), router.OperationTimeout)
			err := device.Remove(op, lease)
			cancel()
			if err == nil || !time.Now().Before(lease.Expires) {
				m.mu.Lock()
				delete(m.leases, key)
				m.mu.Unlock()
			}
		}
	}
	for _, key := range ports {
		if !m.allowed() {
			break
		}
		m.mu.Lock()
		previous := m.leases[key]
		room := previous.Internal != 0 || len(m.leases) < router.MaxMappings
		m.mu.Unlock()
		if !room {
			continue
		}
		op, cancel := m.operation(router.OperationTimeout)
		lease, err := device.Add(op, key.protocol, key.port, previous)
		cancel()
		if lease.Internal != key.port || lease.Protocol != key.protocol || !lease.External.IsValid() || lease.External.Port() == 0 || !lease.External.Addr().Is4() || !lease.External.Addr().IsGlobalUnicast() || lease.External.Addr().IsLoopback() || lease.External.Addr().IsPrivate() {
			continue
		}
		if err != nil || !m.allowed() || lease.Expires.After(time.Now().Add(router.LeaseDuration)) {
			lease.Confirmed = false
		}
		if lease.Expires.After(time.Now().Add(router.LeaseDuration)) {
			lease.Expires = time.Now().Add(router.LeaseDuration)
		}
		m.mu.Lock()
		m.leases[key] = lease
		m.mu.Unlock()
	}
	m.mu.Lock()
	m.state = "unavailable"
	m.next = time.Now().Add(router.LeaseDuration / 3)
	for _, lease := range m.leases {
		if lease.Confirmed && time.Now().Before(lease.Expires) {
			m.state = "active"
			if renew := time.Now().Add(time.Until(lease.Expires) / 3); renew.Before(m.next) {
				m.next = renew
			}
		}
	}
	m.mu.Unlock()
	if m.r.exchange != nil {
		m.r.exchange.signal()
	}
}

func (m *routerMappingScope) removeAll() {
	m.mu.Lock()
	device := m.device
	leases := make(map[routerMappingKey]router.Lease, len(m.leases))
	for key, lease := range m.leases {
		leases[key] = lease
	}
	m.mu.Unlock()
	if device == nil {
		return
	}
	for key, lease := range leases {
		op, cancel := context.WithTimeout(context.Background(), router.OperationTimeout)
		err := device.Remove(op, lease)
		cancel()
		m.mu.Lock()
		if err == nil || !time.Now().Before(lease.Expires) {
			delete(m.leases, key)
		} else {
			lease.Confirmed = false
			m.leases[key] = lease
		}
		m.mu.Unlock()
	}
}

func (m *routerMappingScope) stop() {
	m.stopGrant()
	m.cancel()
	if m.started.Load() {
		<-m.done
	}
}

func (m *routerMappingScope) close() {
	m.closeOnce.Do(func() {
		m.stop()
		m.removeAll()
		m.mu.Lock()
		device := m.device
		m.mu.Unlock()
		if device != nil {
			_ = device.Close()
		}
	})
}

func (m *routerMappingScope) publicationCandidates() []ma.Multiaddr {
	if !m.allowed() {
		return nil
	}
	ports := m.ports()
	wanted := make(map[routerMappingKey]bool, len(ports))
	for _, key := range ports {
		wanted[key] = true
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var addresses []ma.Multiaddr
	for key, lease := range m.leases {
		if !wanted[key] || !lease.Confirmed || !time.Now().Before(lease.Expires) {
			continue
		}
		suffix := fmt.Sprintf("tcp/%d", lease.External.Port())
		if key.protocol == "udp" {
			suffix = fmt.Sprintf("udp/%d/quic-v1", lease.External.Port())
		}
		address, err := ma.NewMultiaddr(fmt.Sprintf("/ip4/%s/%s", lease.External.Addr(), suffix))
		if err == nil {
			addresses = append(addresses, address)
		}
	}
	sort.Slice(addresses, func(i, j int) bool { return addresses[i].String() < addresses[j].String() })
	return addresses
}

func (s *Service) RouterMappingSnapshot() router.Snapshot {
	result := router.Snapshot{State: "off", MappingLimit: router.MaxMappings, LeaseSeconds: int(router.LeaseDuration / time.Second)}
	if s.opts.RouterMapping == nil {
		return result
	}
	wanted := s.opts.RouterMapping.Capture()
	result.Enabled, result.Generation = wanted.Enabled(), wanted.Generation
	result.WANAllowed = s.opts.AllowWAN != nil && s.opts.AllowWAN()
	if result.Enabled {
		result.State = "starting"
		if !result.WANAllowed {
			result.State = "paused"
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.scope
	if r == nil || r.ctx.Err() != nil {
		return result
	}
	result.Available = true
	owner := r.routerMapping
	if owner == nil {
		return result
	}
	ports := owner.ports()
	current := make(map[routerMappingKey]bool, len(ports))
	for _, key := range ports {
		current[key] = true
	}
	owner.mu.Lock()
	result.Owned = len(owner.leases)
	result.State = owner.state
	for key, lease := range owner.leases {
		if current[key] && lease.Confirmed && time.Now().Before(lease.Expires) {
			result.Mappings++
		}
	}
	owner.mu.Unlock()
	if !result.Enabled {
		result.Mappings = 0
		result.State = "off"
		if result.Owned > 0 {
			result.State = "stopping"
		}
		return result
	}
	if owner.grant.Generation != wanted.Generation || !owner.grant.Enabled() || owner.ctx.Err() != nil {
		result.Mappings = 0
		result.State = "starting"
		return result
	}
	if !result.WANAllowed {
		result.Mappings = 0
		result.State = "paused"
		return result
	}
	result.Active = result.Mappings > 0
	if result.Active {
		result.State = "active"
		result.ActiveGeneration = owner.grant.Generation
	} else if result.State == "active" {
		result.State = "starting"
	}
	return result
}
