package internet

import (
	"os"
	"sync"
	"time"
)

// One deadline signal per existing socket direction, with no worker or queued
// request. Deadline changes must interrupt allowance waits as well as native I/O.
type streamingDeadline struct {
	mu      sync.Mutex
	at      time.Time
	changed chan struct{}
}

func (d *streamingDeadline) set(at time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.at = at
	if d.changed != nil {
		close(d.changed)
	}
	d.changed = make(chan struct{})
}

func (d *streamingDeadline) snapshot() (time.Time, <-chan struct{}) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.changed == nil {
		d.changed = make(chan struct{})
	}
	return d.at, d.changed
}

func (c *guardedConn) SetDeadline(at time.Time) error {
	c.deadlineMu.Lock()
	defer c.deadlineMu.Unlock()
	if err := c.Conn.SetDeadline(at); err != nil {
		return err
	}
	c.readDeadline.set(at)
	c.writeDeadline.set(at)
	return nil
}

func (c *guardedConn) SetReadDeadline(at time.Time) error {
	c.deadlineMu.Lock()
	defer c.deadlineMu.Unlock()
	if err := c.Conn.SetReadDeadline(at); err != nil {
		return err
	}
	c.readDeadline.set(at)
	return nil
}

func (c *guardedConn) SetWriteDeadline(at time.Time) error {
	c.deadlineMu.Lock()
	defer c.deadlineMu.Unlock()
	if err := c.Conn.SetWriteDeadline(at); err != nil {
		return err
	}
	c.writeDeadline.set(at)
	return nil
}

func (c *guardedConn) socketAllowance(size int, deadline *streamingDeadline) (func(int), error) {
	// DNS/TLS/upgrade admission keeps its existing immediate failure contract.
	// Only the validated WebSocket hook enables waiting on this existing socket.
	if !c.client.succeeded.Load() {
		finish, ok := c.client.owner.traffic.Reserve(size)
		if !ok {
			return nil, ErrAdmission
		}
		return finish, nil
	}
	for {
		if err := c.client.check(c.ctx); err != nil {
			return nil, err
		}
		at, deadlineChanged := deadline.snapshot()
		if !at.IsZero() && !time.Now().Before(at) {
			return nil, os.ErrDeadlineExceeded
		}
		credit, creditChanged := c.client.trafficCreditSnapshot()
		if finish, funded := credit.Take(size); funded {
			return finish, nil
		}
		finish, budgetChanged, retryAt := c.client.owner.traffic.ReserveOrWait(size)
		if finish != nil {
			return finish, nil
		}
		if budgetChanged == nil {
			return nil, ErrAdmission
		}
		if !at.IsZero() && (retryAt.IsZero() || at.Before(retryAt)) {
			retryAt = at
		}
		var timer *time.Timer
		var wake <-chan time.Time
		if !retryAt.IsZero() {
			timer = time.NewTimer(time.Until(retryAt))
			wake = timer.C
		}
		select {
		case <-c.ctx.Done():
		case <-budgetChanged:
		case <-creditChanged:
		case <-deadlineChanged:
		case <-wake:
		}
		if timer != nil {
			timer.Stop()
		}
	}
}
