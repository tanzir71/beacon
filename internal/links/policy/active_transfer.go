package policy

import (
	"sync"
	"time"
)

type activeTrafficSecond struct {
	second int64
	bytes  int64
}

// ActiveTransfer is a finite raw-I/O capability for an explicit runtime download
// or granted site/file/relay exchange. It is not a destination grant.
// Its owner must close it on every terminal path and settle all outstanding I/O.
type ActiveTransfer struct {
	budget    *TrafficBudget
	remaining int64
	pending   int64
	closed    bool
	released  bool
	native    bool
	file      bool
	relay     bool
}

func (b *TrafficBudget) NewActiveTransfer(bodyBytes int64) (*ActiveTransfer, bool) {
	limits := ResourceHTTP()
	if b == nil || bodyBytes <= 0 || bodyBytes > limits.BodyBytes {
		return nil, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.activeTransfers >= limits.ActiveTransfers {
		return nil, false
	}
	b.activeTransfers++
	// TLS/HTTP/DNS overhead shares this finite owner, including redirects. The
	// response-body guard separately enforces the exact signed body ceiling.
	return &ActiveTransfer{budget: b, remaining: bodyBytes + bodyBytes/16 + limits.OverheadBytes}, true
}

// NewSiteTransfer is held only by a current granted site operation. It shares
// byte accounting with resources but cannot consume their four admission slots.
func (b *TrafficBudget) NewSiteTransfer() (*ActiveTransfer, bool) {
	if b == nil {
		return nil, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	limits := SiteTransfers()
	if b.siteTransfers+b.fileTransfers+b.relayTransfers >= limits.ActiveOwners {
		return nil, false
	}
	b.siteTransfers++
	return &ActiveTransfer{budget: b, remaining: limits.WireBytes, native: true}, true
}

func (b *TrafficBudget) NewFileTransfer(bodyBytes int64) (*ActiveTransfer, bool) {
	limits := FileTransfers()
	if b == nil || bodyBytes <= 0 || bodyBytes > limits.ResponseBytes {
		return nil, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.siteTransfers+b.fileTransfers+b.relayTransfers >= limits.ActiveOwners {
		return nil, false
	}
	b.fileTransfers++
	return &ActiveTransfer{budget: b, remaining: 4*bodyBytes + limits.OverheadBytes, native: true, file: true}, true
}

// NewRelayTransfer is for one already-admitted SDK forwarding endpoint, bounded
// by the standard circuit's advertised data and absolute lifetime.
func (b *TrafficBudget) NewRelayTransfer(directionBytes int64) (*ActiveTransfer, bool) {
	limits := RelayTransfers()
	if b == nil || directionBytes <= 0 || directionBytes > limits.BytesPerDirection {
		return nil, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.siteTransfers+b.fileTransfers+b.relayTransfers >= limits.ActiveOwners {
		return nil, false
	}
	b.relayTransfers++
	return &ActiveTransfer{budget: b, remaining: 4*directionBytes + limits.OverheadBytes, native: true, relay: true}, true
}

func (t *ActiveTransfer) Take(size int) (func(int), bool) {
	return t.take(size, Internet().SocketChunkBytes)
}

// TakeNative also accepts a complete bounded UDP/GSO datagram. TCP callers keep
// the ordinary small socket chunk. This never grants a source or native write.
func (t *ActiveTransfer) TakeNative(size int) (func(int), bool) {
	if t == nil || !t.native {
		return nil, false
	}
	return t.take(size, 65535)
}

func (t *ActiveTransfer) take(size, maximum int) (func(int), bool) {
	if t == nil || t.budget == nil || size <= 0 || size > maximum {
		return nil, false
	}
	b := t.budget
	b.mu.Lock()
	if t.closed || int64(size) > t.remaining {
		b.mu.Unlock()
		return nil, false
	}
	t.remaining -= int64(size)
	t.pending += int64(size)
	b.activePending += int64(size)
	b.mu.Unlock()
	var once sync.Once
	return func(unused int) {
		once.Do(func() {
			if unused < 0 || unused > size {
				unused = 0
			}
			b.mu.Lock()
			defer b.mu.Unlock()
			b.advance(time.Now().Unix())
			t.pending -= int64(size)
			b.activePending -= int64(size)
			t.remaining += int64(unused)
			index := b.latest % int64(len(b.activeSeconds))
			if b.activeSeconds[index].second != b.latest {
				b.activeSeconds[index] = activeTrafficSecond{second: b.latest}
			}
			b.activeSeconds[index].bytes += int64(size - unused)
			t.releaseLocked()
		})
	}, true
}

func (t *ActiveTransfer) Close() {
	if t == nil || t.budget == nil {
		return
	}
	t.budget.mu.Lock()
	defer t.budget.mu.Unlock()
	t.closed = true
	t.releaseLocked()
}

func (t *ActiveTransfer) releaseLocked() {
	if t.closed && t.pending == 0 && !t.released {
		t.released = true
		if t.relay {
			t.budget.relayTransfers--
		} else if t.file {
			t.budget.fileTransfers--
		} else if t.native {
			t.budget.siteTransfers--
		} else {
			t.budget.activeTransfers--
		}
	}
}

func (b *TrafficBudget) activePayloadLocked() int64 {
	var total int64
	for index, entry := range b.activeSeconds {
		if b.latest-entry.second >= Internet().TrafficWindowSeconds {
			b.activeSeconds[index] = activeTrafficSecond{}
		} else {
			total += entry.bytes
		}
	}
	return total
}
