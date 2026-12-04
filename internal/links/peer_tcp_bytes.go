package links

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"sync"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
)

// peerTCPConn wraps the raw socket before Noise and multiplexing. LAN sockets
// bypass this adapter. All WAN owners receive the same root TrafficBudget.
type peerTCPConn struct {
	net.Conn
	ctx           context.Context
	cancel        context.CancelFunc
	traffic       *policy.TrafficBudget
	active        func(int) (func(int), bool, <-chan struct{})
	wait          func() bool
	check         func() error
	stop          func() bool
	once          sync.Once
	err           error
	closed        func()
	deadlineMu    sync.Mutex
	readDeadline  peerSocketDeadline
	writeDeadline peerSocketDeadline
}

type peerSocketDeadline struct {
	mu      sync.Mutex
	at      time.Time
	changed chan struct{}
}

func (d *peerSocketDeadline) set(at time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.at = at
	if d.changed != nil {
		close(d.changed)
	}
	d.changed = make(chan struct{})
}

func (d *peerSocketDeadline) snapshot() (time.Time, <-chan struct{}) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.changed == nil {
		d.changed = make(chan struct{})
	}
	return d.at, d.changed
}

func newPeerTCPConn(ctx context.Context, native net.Conn, traffic *policy.TrafficBudget, wait func() bool, check func() error, closed ...func()) (*peerTCPConn, error) {
	owned, cancel := context.WithCancel(ctx)
	c := &peerTCPConn{Conn: native, ctx: owned, cancel: cancel, traffic: traffic, wait: wait, check: check}
	if len(closed) > 0 {
		c.closed = closed[0]
	}
	c.stop = context.AfterFunc(owned, c.retire)
	if err := c.allowed(); err != nil {
		_ = c.Close()
		return nil, err
	}
	// Dial/listen defaults and the SDK may enable kernel keepalive before the
	// upgrade. Those packets bypass Read/Write and therefore this shared byte
	// guard. Disable them at both incoming and outgoing raw-WAN boundaries.
	if options, ok := native.(interface{ SetKeepAlive(bool) error }); ok {
		if err := options.SetKeepAlive(false); err != nil {
			_ = c.Close()
			return nil, err
		}
	}
	return c, nil
}

func (c *peerTCPConn) allowed() error {
	if err := c.ctx.Err(); err != nil {
		return err
	}
	if c.check != nil {
		return c.check()
	}
	return nil
}

func (c *peerTCPConn) retire() {
	c.once.Do(func() {
		c.cancel()
		c.err = c.Conn.Close()
		if c.closed != nil {
			c.closed()
		}
	})
}

func (c *peerTCPConn) Close() error {
	c.stop()
	c.retire()
	return c.err
}

func (c *peerTCPConn) allowance(size int, deadline *peerSocketDeadline) (func(int), error) {
	for {
		if err := c.allowed(); err != nil {
			return nil, err
		}
		at, changed := deadline.snapshot()
		if !at.IsZero() && !time.Now().Before(at) {
			return nil, os.ErrDeadlineExceeded
		}
		var activeChanged <-chan struct{}
		if c.active != nil {
			finish, owned, changed := c.active(size)
			if finish != nil {
				return finish, nil
			}
			if owned {
				return nil, ErrBusy // Exhausted active owners cannot borrow idle bytes.
			}
			activeChanged = changed
		}
		if c.wait == nil || !c.wait() {
			if finish, ok := c.traffic.Reserve(size); ok {
				return finish, nil
			}
			return nil, ErrBusy
		}
		finish, budgetChanged, retryAt := c.traffic.ReserveOrWait(size)
		if finish != nil {
			return finish, nil
		}
		if budgetChanged == nil {
			return nil, ErrBusy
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
		case <-activeChanged:
		case <-changed:
		case <-wake:
		}
		if timer != nil {
			timer.Stop()
		}
	}
}

func (c *peerTCPConn) transfer(data []byte, native func([]byte) (int, error), deadline *peerSocketDeadline) (int, error) {
	if err := c.allowed(); err != nil {
		_ = c.Close()
		return 0, err
	}
	if len(data) == 0 {
		return 0, nil
	}
	data = data[:min(len(data), policy.Internet().SocketChunkBytes)]
	finish, err := c.allowance(len(data), deadline)
	if err != nil {
		return 0, err
	}
	if err := c.allowed(); err != nil {
		finish(len(data))
		_ = c.Close()
		return 0, err
	}
	n, err := native(data)
	if n < 0 || n > len(data) {
		finish(0)
		_ = c.Close()
		return 0, io.ErrUnexpectedEOF
	}
	finish(len(data) - n)
	if denied := c.allowed(); denied != nil {
		_ = c.Close()
		return 0, denied
	}
	return n, err
}

func (c *peerTCPConn) Read(data []byte) (int, error) {
	data = data[:min(len(data), policy.Internet().PeerReadBytes)]
	return c.transfer(data, c.Conn.Read, &c.readDeadline)
}

func (c *peerTCPConn) Write(data []byte) (int, error) {
	total := 0
	for len(data) > 0 {
		n, err := c.transfer(data, c.Conn.Write, &c.writeDeadline)
		total += n
		data = data[n:]
		if err != nil {
			return total, err
		}
		if n == 0 {
			return total, io.ErrShortWrite
		}
	}
	return total, nil
}

func (c *peerTCPConn) SetDeadline(at time.Time) error {
	c.deadlineMu.Lock()
	defer c.deadlineMu.Unlock()
	if err := c.Conn.SetDeadline(at); err != nil {
		return err
	}
	c.readDeadline.set(at)
	c.writeDeadline.set(at)
	return nil
}

func (c *peerTCPConn) SetReadDeadline(at time.Time) error {
	c.deadlineMu.Lock()
	defer c.deadlineMu.Unlock()
	if err := c.Conn.SetReadDeadline(at); err != nil {
		return err
	}
	c.readDeadline.set(at)
	return nil
}

func (c *peerTCPConn) SetWriteDeadline(at time.Time) error {
	c.deadlineMu.Lock()
	defer c.deadlineMu.Unlock()
	if err := c.Conn.SetWriteDeadline(at); err != nil {
		return err
	}
	c.writeDeadline.set(at)
	return nil
}

// Delegate only TCP options, never native I/O methods that bypass accounting.
func (c *peerTCPConn) SetLinger(seconds int) error {
	if native, ok := c.Conn.(interface{ SetLinger(int) error }); ok {
		return native.SetLinger(seconds)
	}
	return errors.ErrUnsupported
}
func (c *peerTCPConn) SetKeepAlive(_ bool) error {
	if native, ok := c.Conn.(interface{ SetKeepAlive(bool) error }); ok {
		// Preserve the SDK option interface without authorizing kernel traffic
		// outside the owned, budgeted protocol streams.
		return native.SetKeepAlive(false)
	}
	return errors.ErrUnsupported
}
func (c *peerTCPConn) SetKeepAlivePeriod(_ time.Duration) error {
	// Some native period setters also enable keepalive (including Windows).
	// Never call one on an owned WAN socket, even after an earlier disable.
	return c.SetKeepAlive(false)
}
