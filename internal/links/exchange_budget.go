package links

import (
	"sync"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/tanzir71/beacon/internal/links/policy"
)

type exchangeAllowance struct {
	start    time.Time
	requests int
	bytes    [2]int
	records  [2]int
}

// Owned by Service rather than a connection/scope, so reconnect and policy
// restart cannot replenish a peer's current window. No unauthenticated keys enter.
type exchangeBudget struct {
	mu     sync.Mutex
	peers  map[peer.ID]*exchangeAllowance
	global exchangeAllowance
}

func (b *exchangeBudget) request(id peer.ID, now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	limits := policy.Exchange()
	window := time.Duration(limits.WindowSeconds) * time.Second
	if id.Validate() != nil {
		return false
	}
	if b.global.start.IsZero() || now.Sub(b.global.start) >= window {
		b.global = exchangeAllowance{start: now}
	}
	if now.Before(b.global.start) || b.global.requests >= limits.RequestsGlobal {
		return false
	}
	if b.peers == nil {
		b.peers = make(map[peer.ID]*exchangeAllowance)
	}
	p := b.peers[id]
	if p == nil || now.Sub(p.start) >= window {
		for key, entry := range b.peers {
			if now.Sub(entry.start) >= window {
				delete(b.peers, key)
			}
		}
		if len(b.peers) >= maxPeers {
			return false
		}
		p = &exchangeAllowance{start: now}
		b.peers[id] = p
	}
	if now.Before(p.start) || p.requests >= limits.RequestsPerPeer {
		return false
	}
	p.requests++
	b.global.requests++
	return true
}

func (b *exchangeBudget) spend(id peer.ID, now time.Time, inbound bool, bytes, records int) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	limits := policy.Exchange()
	p := b.peers[id]
	if bytes < 0 || records < 0 || p == nil || now.Before(p.start) || now.Sub(p.start) >= time.Duration(limits.WindowSeconds)*time.Second {
		return false
	}
	direction := 0
	if !inbound {
		direction = 1
	}
	if bytes > limits.BytesPerPeer-p.bytes[direction] || bytes > limits.BytesGlobal-b.global.bytes[direction] || records > limits.RecordsPerPeer-p.records[direction] || records > limits.RecordsGlobal-b.global.records[direction] {
		return false
	}
	p.bytes[direction] += bytes
	p.records[direction] += records
	b.global.bytes[direction] += bytes
	b.global.records[direction] += records
	return true
}
