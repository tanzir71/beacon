package policy

import (
	"sync"
	"time"
)

type activeTrafficSecond struct {
	second int64
	bytes  int64
}

// ActiveTransfer is a finite raw-I/O capability for one explicit signed runtime
// download. It is not a background/keepalive allowance or destination grant.
// Its owner must close it on every terminal path and settle all outstanding I/O.
type ActiveTransfer struct {
	budget    *TrafficBudget
	remaining int64
	pending   int64
	closed    bool
	released  bool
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

func (t *ActiveTransfer) Take(size int) (func(int), bool) {
	if t == nil || t.budget == nil || size <= 0 || size > Internet().SocketChunkBytes {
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
		t.budget.activeTransfers--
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
