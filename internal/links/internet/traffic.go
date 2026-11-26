package internet

import (
	"context"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
)

// WithTrafficAllowance funds a bounded request/reply before any frame starts.
// Waiting has the caller/source lifetime; the caller must separately retain its
// original deadlines once I/O starts. wait=false never queues maintenance work.
// Admission failure never calls operation or changes a healthy socket deadline.
func (c *Client) WithTrafficAllowance(ctx context.Context, plainBytes int, wait bool, operation func(context.Context) error) error {
	limits := policy.Internet()
	if plainBytes <= 0 || int64(plainBytes) > limits.WSMessageBytes || operation == nil || !c.succeeded.Load() || !c.beginOperation() {
		return ErrAdmission
	}
	defer c.operations.Done()
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(c.ctx, cancel)
	defer func() { stop(); cancel() }()
	if wait {
		select {
		case c.trafficGate <- struct{}{}:
		case <-ctx.Done():
			return ErrAdmission
		}
	} else {
		select {
		case c.trafficGate <- struct{}{}:
		default:
			return ErrAdmission
		}
	}
	defer func() { <-c.trafficGate }()
	// TLS 1.3 records and the masked WS header fit a conservative proportional
	// allowance, plus bounded protocol-control slack. This is not extra credit:
	// actual encrypted chunks spend the same shared 59,000-byte allowance.
	size := plainBytes + 14 + ((plainBytes+limits.WSAllowanceUnitBytes-1)/limits.WSAllowanceUnitBytes)*limits.WSAllowanceUnitOverheadBytes + limits.WSExchangePaddingBytes
	if size > limits.SocketBytesMinute {
		return ErrAdmission
	}
	for {
		if c.check(ctx) != nil {
			return ErrAdmission
		}
		credit, changed, due := c.owner.traffic.ReserveCreditOrWait(size)
		if credit != nil {
			defer credit.Close()
			c.mu.Lock()
			c.credit = credit
			c.mu.Unlock()
			defer func() { c.mu.Lock(); c.credit = nil; c.mu.Unlock() }()
			if c.check(ctx) != nil {
				return ErrAdmission
			}
			return operation(ctx)
		}
		if !wait || changed == nil {
			return ErrAdmission
		}
		var timer *time.Timer
		var next <-chan time.Time
		if !due.IsZero() {
			timer = time.NewTimer(max(time.Until(due), time.Millisecond))
			next = timer.C
		}
		select {
		case <-ctx.Done():
			if timer != nil {
				timer.Stop()
			}
			return ErrAdmission
		case <-changed:
		case <-next:
		}
		if timer != nil {
			timer.Stop()
		}
	}
}
