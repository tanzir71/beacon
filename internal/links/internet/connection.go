package internet

import (
	"context"
	"net"
	"sync"

	"github.com/tanzir71/beacon/internal/links/policy"
)

type guardedConn struct {
	net.Conn
	client  *Client
	ctx     context.Context
	cancel  context.CancelFunc
	release func()
	once    sync.Once
	err     error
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

func (c *guardedConn) transfer(data []byte, operation func([]byte) (int, error)) (int, error) {
	if err := c.client.check(c.ctx); err != nil {
		_ = c.Close()
		return 0, err
	}
	if len(data) == 0 {
		return 0, nil
	}
	data = data[:min(len(data), policy.Internet().SocketChunkBytes)]
	refund, ok := c.client.owner.traffic.Reserve(len(data))
	if !ok {
		_ = c.Close()
		return 0, ErrAdmission
	}
	n, err := operation(data)
	refund(len(data) - n)
	if err := c.client.check(c.ctx); err != nil {
		_ = c.Close()
		return 0, err
	}
	return n, err
}

func (c *guardedConn) Read(data []byte) (int, error) { return c.transfer(data, c.Conn.Read) }
func (c *guardedConn) Write(data []byte) (int, error) {
	// net.Conn.Write promises an error for a short write; chunk internally.
	total := 0
	for len(data) > 0 {
		n, err := c.transfer(data, c.Conn.Write)
		total += n
		data = data[n:]
		if err != nil {
			return total, err
		}
	}
	return total, nil
}
