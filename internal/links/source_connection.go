package links

import (
	"context"
	"sync"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/transport"
)

// One bounded callback per admitted connection; no polling worker. Closing the
// connection unregisters the source watch and joins any concurrent retirement.
type sourceConnection struct {
	transport.CapableConn
	source  context.Context
	cancel  context.CancelFunc
	stop    func() bool
	once    sync.Once
	done    chan struct{}
	err     error
	retired func()
}

func bindSourceConnection(source context.Context, conn transport.CapableConn, cancel context.CancelFunc, retired ...func()) (transport.CapableConn, error) {
	bound := &sourceConnection{CapableConn: conn, source: source, cancel: cancel, done: make(chan struct{})}
	if len(retired) > 0 {
		bound.retired = retired[0]
	}
	bound.stop = context.AfterFunc(source, func() { bound.retire(0) })
	if err := source.Err(); err != nil {
		_ = bound.Close()
		return nil, err
	}
	return bound, nil
}

func (c *sourceConnection) retire(code network.ConnErrorCode) {
	c.once.Do(func() {
		// Stop allowance waits before native Close joins its send/receive work.
		// The native resource scope remains owned until Close actually returns.
		c.cancel()
		if code == 0 {
			c.err = c.CapableConn.Close()
		} else {
			c.err = c.CapableConn.CloseWithError(code)
		}
		if c.retired != nil {
			c.retired()
		}
		close(c.done)
	})
}

func (c *sourceConnection) Close() error { return c.CloseWithError(0) }

func (c *sourceConnection) CloseWithError(code network.ConnErrorCode) error {
	c.stop()
	c.retire(code)
	<-c.done
	return c.err
}

func (c *sourceConnection) OpenStream(ctx context.Context) (network.MuxedStream, error) {
	if err := c.source.Err(); err != nil {
		return nil, err
	}
	return c.CapableConn.OpenStream(ctx)
}

func (c *sourceConnection) AcceptStream() (network.MuxedStream, error) {
	if err := c.source.Err(); err != nil {
		return nil, err
	}
	return c.CapableConn.AcceptStream()
}

// Preserve optional SDK connection statistics, notably limited relay circuits.
func (c *sourceConnection) Stat() network.ConnStats {
	if connection, ok := c.CapableConn.(network.ConnStat); ok {
		return connection.Stat()
	}
	return network.ConnStats{}
}
