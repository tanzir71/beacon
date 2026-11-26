package policy

import (
	"sync"
	"time"
)

type trafficSecond struct {
	second int64
	bytes  int
}

// TrafficBudget bounds socket payload across all owners sharing this instance.
// The conservative 61-second window includes every byte from the last minute.
// It is retained across service restarts; it is not a wire-bandwidth measurement.
type TrafficBudget struct {
	mu      sync.Mutex
	seconds [trafficWindowSeconds]trafficSecond
	latest  int64
	pending int
}

// NewTrafficBudget performs no I/O or clock read.
func NewTrafficBudget() *TrafficBudget { return &TrafficBudget{} }

// Reserve fails closed rather than queueing unbounded network work. The caller
// MUST finish each reservation with the count of unused bytes, including zero.
// Pending I/O never expires; completed bytes enter the window at completion, so
// an old blocked read cannot escape the current minute. Finish is idempotent.
func (b *TrafficBudget) Reserve(size int) (refund func(int), ok bool) {
	return b.reserveAt(size, time.Now())
}

func (b *TrafficBudget) reserveAt(size int, now time.Time) (func(int), bool) {
	limits := Internet()
	if b == nil || size <= 0 || size > limits.SocketBytesMinute || now.Unix() <= 0 {
		return nil, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	total := b.advance(now.Unix())
	if total+b.pending+size > limits.SocketBytesMinute {
		return nil, false
	}
	b.pending += size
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
		})
	}, true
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
