package events

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"time"

	"github.com/tanzir71/beacon/internal/links/reach"
)

func (a *internetSession) noteReachAnswer() {
	a.answeredAt.Store(time.Now().UnixNano())
}

// reachObservation reads only this client's current authenticated source epoch,
// live policy and recorded protocol answers. Ready/handshake alone is not an
// answer. It performs no store, resolver, clock refresh, Ping or other I/O.
func (c *InternetClient) reachObservation(now time.Time) (reach.Observation, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	a := c.active
	if a == nil || a.ctx.Err() != nil || !a.ready.Load() || !a.transport.IsCurrent(a.ctx) {
		return reach.Observation{}, false
	}
	stamp := a.answeredAt.Load()
	if stamp == 0 {
		return reach.Observation{}, false
	}
	at := time.Unix(0, stamp)
	if now.Sub(at) >= reach.FreshFor || at.After(now.Add(5*time.Second)) {
		return reach.Observation{}, false
	}
	endpoint, err := url.Parse(a.endpoint)
	if err != nil || endpoint.Scheme != "wss" || endpoint.Host == "" {
		return reach.Observation{}, false
	}
	transport := reach.TCP443
	if endpoint.Port() != "" && endpoint.Port() != "443" {
		transport = reach.TCP
	}
	target := a.endpoint
	if len(target) > 512 {
		// Keep the original evidence ceiling for a long signed endpoint. Its
		// full URL remains visible in the private list; the digest distinguishes
		// different paths without introducing a truncated, dialable address.
		digest := sha256.Sum256([]byte(target))
		target = "wss://" + endpoint.Host + "/ [sha256:" + hex.EncodeToString(digest[:]) + "]"
	}
	if len(target) > 512 {
		return reach.Observation{}, false
	}
	return reach.Observation{Target: target, Source: reach.InternetRelay, Transport: transport, Answered: true, At: at}, true
}

// InternetReachSnapshot exposes fresh response evidence from Events' existing
// at-most-four owned WSS clients. Construction/stopped/retiring/denied sources
// cannot create positive reach. Source identifiers stay in the private API.
func (s *Service) InternetReachSnapshot() reach.Snapshot {
	now := time.Now()
	m := s.internet
	if m == nil {
		return reach.Infer(now, reach.Coverage{}, nil)
	}
	allowed := s.currentDeliveryPolicy().Allows("internet", false)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ctx == nil || m.ctx.Err() != nil || !m.options.Transport.Supported() {
		return reach.Infer(now, reach.Coverage{}, nil)
	}
	observations := make([]reach.Observation, 0, len(m.workers))
	until := now.Add(reach.FreshFor).Unix()
	if expires, ok := m.ctx.Deadline(); ok {
		until = min(until, expires.Unix())
	}
	if allowed {
		for _, worker := range m.workers {
			if worker.retiring || worker.route.ExpiresAt <= now.Unix() {
				continue
			}
			if observation, ok := worker.client.reachObservation(now); ok {
				observations = append(observations, observation)
				until = min(until, worker.route.ExpiresAt)
			}
		}
	}
	result := reach.Infer(now, reach.Coverage{Internet: true}, observations)
	result.ValidUntil = min(result.ValidUntil, until)
	return result
}
