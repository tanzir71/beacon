package policy

import (
	"sync"
	"time"
)

type trafficSecond struct {
	second int64
	bytes  int
}

// TrafficBudget bounds ordinary socket payload and finite explicit transfers
// across all owners sharing this instance. Their usage is reported separately.
// The conservative 61-second windows include every completed byte in that time.
// It is retained across service restarts; it is not a wire-bandwidth measurement.
type TrafficBudget struct {
	mu              sync.Mutex
	seconds         [trafficWindowSeconds]trafficSecond
	latest          int64
	pending         int
	changed         chan struct{}
	requests        [internetConnections]*TrafficRequest
	starting        int
	activeSeconds   [trafficWindowSeconds]activeTrafficSecond
	activePending   int64
	activeTransfers int
	siteTransfers   int
	fileTransfers   int
	relayTransfers  int
}

// NewTrafficBudget performs no I/O or clock read.
func NewTrafficBudget() *TrafficBudget { return &TrafficBudget{} }

// TrafficSnapshot counts ordinary/idle and explicit active payload separately,
// including still-owned I/O. LimitBytes applies only to ordinary traffic; active
// owners have finite signed-artifact or granted-site caps. This is not a wire measurement.
type TrafficSnapshot struct {
	PayloadBytes, PendingBytes, LimitBytes, WaitingExchanges, StartingConnections int
	ActivePayloadBytes, ActivePendingBytes                                        int64
	ActiveTransfers                                                               int
	RuntimeTransfers, SiteTransfers, FileTransfers, RelayTransfers                int
}

// Snapshot returns aggregate current-window usage without addresses or names.
func (b *TrafficBudget) Snapshot() TrafficSnapshot {
	if b == nil {
		return TrafficSnapshot{}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	waiting := 0
	for _, request := range b.requests {
		if request != nil {
			waiting++
		}
	}
	idle := b.advance(time.Now().Unix())
	return TrafficSnapshot{PayloadBytes: idle, PendingBytes: b.pending, LimitBytes: Internet().SocketBytesMinute, WaitingExchanges: waiting, StartingConnections: b.starting, ActivePayloadBytes: b.activePayloadLocked(), ActivePendingBytes: b.activePending, ActiveTransfers: b.activeTransfers + b.siteTransfers + b.fileTransfers + b.relayTransfers, RuntimeTransfers: b.activeTransfers, SiteTransfers: b.siteTransfers, FileTransfers: b.fileTransfers, RelayTransfers: b.relayTransfers}
}

// Reserve fails closed rather than queueing unbounded network work. The caller
// MUST finish each reservation with the count of unused bytes, including zero.
// Pending I/O never expires; completed bytes enter the window at completion, so
// an old blocked read cannot escape the current minute. Finish is idempotent.
func (b *TrafficBudget) Reserve(size int) (refund func(int), ok bool) {
	return b.reserveAt(size, time.Now())
}

func (b *TrafficBudget) reserveAt(size int, now time.Time) (func(int), bool) {
	finish, _, _ := b.reserve(size, now, false)
	return finish, finish != nil
}

// ReserveOrWait never starts I/O or grants bytes to waiting work. A nil finish
// with a non-nil changed channel means retry after a refund/completion signal or
// retryAt, whichever comes first. Pending I/O has no expiry. Invalid requests
// have no wake channel. The caller owns its wait, deadline and cancellation;
// this raw-I/O observation allocates no goroutine, timer or per-waiter queue.
func (b *TrafficBudget) ReserveOrWait(size int) (finish func(int), changed <-chan struct{}, retryAt time.Time) {
	return b.reserve(size, time.Now(), true)
}

func (b *TrafficBudget) reserve(size int, now time.Time, observe bool) (func(int), <-chan struct{}, time.Time) {
	ok, changed, due := b.reserveBytes(size, now, observe)
	if !ok {
		return nil, changed, due
	}
	return b.finishTicket(size), nil, time.Time{}
}

func (b *TrafficBudget) reserveBytes(size int, now time.Time, observe bool) (bool, <-chan struct{}, time.Time) {
	limits := Internet()
	if b == nil || size <= 0 || size > limits.SocketBytesMinute || now.Unix() <= 0 {
		return false, nil, time.Time{}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.reserveBytesLocked(size, now, observe)
}

func (b *TrafficBudget) reserveBytesLocked(size int, now time.Time, observe bool) (bool, <-chan struct{}, time.Time) {
	limits := Internet()
	total := b.advance(now.Unix())
	if total+b.pending+size > limits.SocketBytesMinute {
		if !observe {
			return false, nil, time.Time{}
		}
		var first int64
		for _, entry := range b.seconds {
			if entry.bytes > 0 && (first == 0 || entry.second < first) {
				first = entry.second
			}
		}
		var retryAt time.Time
		if first != 0 {
			retryAt = time.Unix(first+limits.TrafficWindowSeconds, 0)
		}
		return false, b.observeLocked(), retryAt
	}
	b.pending += size
	return true, nil, time.Time{}
}

// finishTicket settles bytes that were ALREADY reserved. A transferred chunk
// retains pending ownership until its actual socket operation completes.
func (b *TrafficBudget) finishTicket(size int) func(int) {
	var once sync.Once
	return func(unused int) {
		once.Do(func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			b.advance(time.Now().Unix())
			b.pending -= size
			if unused < 0 || unused > size {
				unused = 0
			}
			index := b.latest % int64(len(b.seconds))
			b.seconds[index].second = b.latest
			b.seconds[index].bytes += size - unused
			b.notifyLocked()
		})
	}
}

func (b *TrafficBudget) observeLocked() <-chan struct{} {
	if b.changed == nil {
		b.changed = make(chan struct{})
	}
	return b.changed
}

func (b *TrafficBudget) notifyLocked() {
	if b.changed != nil {
		close(b.changed)
		b.changed = nil
	}
}

func (b *TrafficBudget) advance(second int64) int {
	b.latest = max(second, b.latest)
	total := 0
	for index := range b.seconds {
		if b.latest-b.seconds[index].second >= Internet().TrafficWindowSeconds {
			b.seconds[index] = trafficSecond{}
		}
		total += b.seconds[index].bytes
	}
	return total
}
