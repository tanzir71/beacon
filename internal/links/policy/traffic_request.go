package policy

import (
	"sync"
	"time"
)

// BeginHandshake protects a pending guarded upgrade from new funded exchanges.
// It reserves no bytes and grants no dial or physical connection authority.
// Native socket work still uses the same budget. Finish on validated upgrade or
// failure/close; the fixed four-slot count cannot grow with unbounded callers.
func (b *TrafficBudget) BeginHandshake() (func(), bool) {
	if b == nil {
		return nil, false
	}
	b.mu.Lock()
	if b.starting >= internetConnections {
		b.mu.Unlock()
		return nil, false
	}
	b.starting++
	b.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			b.starting--
			b.notifyLocked()
		})
	}, true
}

// TrafficRequest owns a position in the bounded exchange-funding queue. It
// grants no bytes, I/O or source authority until ReserveOrWait returns credit.
// The caller MUST Close on cancellation/return, even after admission succeeds.
type TrafficRequest struct {
	budget   *TrafficBudget
	size     int
	closed   bool // protected by budget.mu
	bypasses int  // bounded smaller exchanges admitted while this head cannot fit
}

// NewCreditRequest creates one bounded exchange-funding request. Callers must
// serialize requests per source before joining this queue.
// The fixed queue has the same four-slot ceiling as physical Internet capacity.
// It allocates no worker or timer and shares the original byte allowance.
func (b *TrafficBudget) NewCreditRequest(size int) *TrafficRequest {
	if b == nil || size <= 0 || size > Internet().SocketBytesMinute {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for index, current := range b.requests {
		if current == nil {
			request := &TrafficRequest{budget: b, size: size}
			b.requests[index] = request
			return request
		}
	}
	return nil
}

// ReserveOrWait gives the oldest affordable request priority. An unaffordable
// head permits at most three smaller exchanges before it must be served. This
// lets receipt-sized work use spare bytes without indefinitely delaying a large
// recovery. Only the head arms the original completed-byte expiry timer.
// Native socket reservations remain independent so in-flight I/O can complete.
func (r *TrafficRequest) ReserveOrWait() (*TrafficCredit, <-chan struct{}, time.Time) {
	if r == nil || r.budget == nil {
		return nil, nil, time.Time{}
	}
	b := r.budget
	b.mu.Lock()
	defer b.mu.Unlock()
	if r.closed {
		return nil, nil, time.Time{}
	}
	if b.starting != 0 {
		return nil, b.observeLocked(), time.Time{}
	}
	now := time.Now()
	if now.Unix() <= 0 {
		return nil, nil, time.Time{}
	}
	head := b.requests[0]
	if head != r {
		total := b.advance(now.Unix())
		if head.bypasses >= internetConnections-1 || total+b.pending+head.size <= Internet().SocketBytesMinute {
			return nil, b.observeLocked(), time.Time{}
		}
	}
	ok, changed, due := b.reserveBytesLocked(r.size, now, true)
	if !ok {
		if head != r {
			due = time.Time{}
		}
		return nil, changed, due
	}
	if head != r {
		head.bypasses++
	}
	b.removeRequestLocked(r)
	return &TrafficCredit{budget: b, remaining: r.size}, nil, time.Time{}
}

// Close removes only waiting ownership. It cannot refund an admitted credit or
// pending native I/O, and repeated/concurrent calls are harmless.
func (r *TrafficRequest) Close() {
	if r == nil || r.budget == nil {
		return
	}
	b := r.budget
	b.mu.Lock()
	defer b.mu.Unlock()
	if !r.closed {
		b.removeRequestLocked(r)
	}
}

func (b *TrafficBudget) removeRequestLocked(r *TrafficRequest) {
	for index, current := range b.requests {
		if current == r {
			copy(b.requests[index:], b.requests[index+1:])
			b.requests[len(b.requests)-1] = nil
			r.closed = true
			b.notifyLocked()
			return
		}
	}
}
