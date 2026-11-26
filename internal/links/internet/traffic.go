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
	return c.WithTrafficAllowanceUntilChange(ctx, plainBytes, wait, nil, operation)
}

// WithTrafficAllowanceUntilChange abandons obsolete local work only while
// admission is waiting. A change never interrupts an operation after it starts.
func (c *Client) WithTrafficAllowanceUntilChange(ctx context.Context, plainBytes int, wait bool, changes <-chan struct{}, operation func(context.Context) error) error {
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
		case <-changes:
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
	var request *policy.TrafficRequest
	if wait {
		request = c.owner.traffic.NewCreditRequest(size)
		if request == nil {
			return ErrAdmission
		}
		defer request.Close()
	}
	for {
		if c.check(ctx) != nil {
			return ErrAdmission
		}
		select {
		case <-changes:
			return ErrAdmission
		default:
		}
		var credit *policy.TrafficCredit
		var changed <-chan struct{}
		var due time.Time
		if request != nil {
			credit, changed, due = request.ReserveOrWait()
		} else {
			credit, changed, due = c.owner.traffic.ReserveCreditOrWait(size)
		}
		if credit != nil {
			defer credit.Close()
			c.setTrafficCredit(credit)
			defer c.setTrafficCredit(nil)
			if c.check(ctx) != nil {
				return ErrAdmission
			}
			select {
			case <-changes:
				return ErrAdmission
			default:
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
		case <-changes:
			if timer != nil {
				timer.Stop()
			}
			return ErrAdmission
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

func (c *Client) trafficCreditSnapshot() (*policy.TrafficCredit, <-chan struct{}) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.creditChanged == nil {
		c.creditChanged = make(chan struct{})
	}
	return c.credit, c.creditChanged
}

func (c *Client) setTrafficCredit(credit *policy.TrafficCredit) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.credit = credit
	if c.creditChanged != nil {
		close(c.creditChanged)
		c.creditChanged = nil
	}
}
