package internet

import (
	"context"
	"errors"
	"net"
	"os"
	"sync"

	"github.com/tanzir71/beacon/internal/links/policy"
)

type guardedConn struct {
	net.Conn
	client        *Client
	ctx           context.Context
	cancel        context.CancelFunc
	release       func()
	once          sync.Once
	err           error
	readDeadline  streamingDeadline
	writeDeadline streamingDeadline
	deadlineMu    sync.Mutex
}

func (c *guardedConn) Close() error {
	c.once.Do(func() {
		c.cancel()
		c.err = c.Conn.Close()
		c.release()
		c.client.mu.Lock()
		delete(c.client.conns, c)
		c.client.mu.Unlock()
	})
	return c.err
}

func (c *guardedConn) transfer(data []byte, operation func([]byte) (int, error), deadline *streamingDeadline) (int, error) {
	if !c.client.beginOperation() {
		return 0, ErrAdmission
	}
	defer c.client.operations.Done()
	if err := c.client.check(c.ctx); err != nil {
		_ = c.Close()
		return 0, err
	}
	if len(data) == 0 {
		return 0, nil
	}
	data = data[:min(len(data), policy.Internet().SocketChunkBytes)]
	var refund func(int)
	var err error
	if c.client.active != nil {
		var funded bool
		refund, funded = c.client.active.Take(len(data))
		if !funded {
			err = ErrAdmission
		}
	} else {
		c.client.mu.Lock()
		credit := c.client.credit
		c.client.mu.Unlock()
		var funded bool
		refund, funded = credit.Take(len(data))
		if !funded {
			refund, err = c.socketAllowance(len(data), deadline)
		}
	}
	if err != nil {
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			_ = c.Close()
		}
		return 0, err
	}
	n, err := operation(data)
	refund(len(data) - n)
	if err := c.client.check(c.ctx); err != nil {
		_ = c.Close()
		return 0, err
	}
	return n, err
}

func (c *guardedConn) Read(data []byte) (int, error) {
	return c.transfer(data, c.Conn.Read, &c.readDeadline)
}
func (c *guardedConn) Write(data []byte) (int, error) {
	// net.Conn.Write promises an error for a short write; chunk internally.
	total := 0
	for len(data) > 0 {
		n, err := c.transfer(data, c.Conn.Write, &c.writeDeadline)
		total += n
		data = data[n:]
		if err != nil {
			return total, err
		}
	}
	return total, nil
}
