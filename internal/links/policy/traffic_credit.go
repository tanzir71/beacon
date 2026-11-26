package policy

import (
	"sync"
	"time"
)

// TrafficCredit funds a bounded exchange before it starts. It grants no I/O or
// destination authority. Only actual completed socket chunks spend its bytes.
type TrafficCredit struct {
	budget    *TrafficBudget
	mu        sync.Mutex
	remaining int
	closed    bool
}

// ReserveCreditOrWait uses the SAME pending/window allowance as Reserve. A
// missing credit grants nothing; changed/due describe when admission may change.
// This observes without joining the queue and cannot barge ahead of its owners.
// Waiting exchanges use NewCreditRequest to retain their bounded queue position.
func (b *TrafficBudget) ReserveCreditOrWait(size int) (*TrafficCredit, <-chan struct{}, time.Time) {
	now := time.Now()
	if b == nil || size <= 0 || size > Internet().SocketBytesMinute || now.Unix() <= 0 {
		return nil, nil, time.Time{}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.requests[0] != nil || b.starting != 0 {
		return nil, b.observeLocked(), time.Time{}
	}
	ok, changed, due := b.reserveBytesLocked(size, now, true)
	if !ok {
		return nil, changed, due
	}
	return &TrafficCredit{budget: b, remaining: size}, nil, time.Time{}
}

// Take transfers an already-funded chunk. Complete it once with unused bytes.
// While the exchange is open, unused bytes remain funded for its later chunks.
// After Close, pending chunks still settle at their actual completion time.
func (c *TrafficCredit) Take(size int) (func(int), bool) {
	if c == nil || size <= 0 {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || size > c.remaining {
		return nil, false
	}
	c.remaining -= size
	var once sync.Once
	return func(unused int) {
		once.Do(func() {
			if unused < 0 || unused > size {
				unused = 0
			}
			c.mu.Lock()
			defer c.mu.Unlock()
			if c.closed {
				c.budget.finishTicket(size)(unused)
				return
			}
			c.remaining += unused
			if used := size - unused; used > 0 {
				c.budget.finishTicket(used)(0)
			}
		})
	}, true
}

// Close returns only unallocated bytes. It never releases or expires pending
// native I/O, and never needs a worker, timer or wait for those chunks.
func (c *TrafficCredit) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	c.closed = true
	unused := c.remaining
	c.remaining = 0
	if unused > 0 {
		c.budget.finishTicket(unused)(unused)
	}
}
