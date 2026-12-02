package links

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/transport"
)

type retiringSourceConnection struct {
	transport.CapableConn
	entered chan network.ConnErrorCode
	release <-chan struct{}
	closes  atomic.Int32
	opens   atomic.Int32
}

func (c *retiringSourceConnection) Close() error { return c.CloseWithError(0) }
func (c *retiringSourceConnection) CloseWithError(code network.ConnErrorCode) error {
	c.closes.Add(1)
	c.entered <- code
	<-c.release
	return ErrRejected
}
func (c *retiringSourceConnection) OpenStream(context.Context) (network.MuxedStream, error) {
	c.opens.Add(1)
	return nil, ErrRejected
}
func (c *retiringSourceConnection) AcceptStream() (network.MuxedStream, error) {
	c.opens.Add(1)
	return nil, ErrRejected
}

func TestSourceConnectionCloseJoinsRevocationAndKeepsErrorCode(t *testing.T) {
	for _, revoked := range []bool{false, true} {
		t.Run(map[bool]string{false: "local-close", true: "source-revoked"}[revoked], func(t *testing.T) {
			release := make(chan struct{})
			defer close(release)
			backend := &retiringSourceConnection{entered: make(chan network.ConnErrorCode, 2), release: release}
			source, cancel := context.WithCancel(t.Context())
			defer cancel()
			conn, err := bindSourceConnection(source, backend, cancel)
			if err != nil {
				t.Fatal(err)
			}
			closed := make(chan error, 1)
			wantCode := network.ConnResourceLimitExceeded
			if revoked {
				cancel()
				wantCode = 0
			} else {
				go func() { closed <- conn.CloseWithError(wantCode) }()
			}
			select {
			case code := <-backend.entered:
				if code != wantCode {
					t.Fatal("connection error code changed", code, wantCode)
				}
			case <-time.After(time.Second):
				t.Fatal("connection did not begin retirement")
			}
			if source.Err() == nil {
				t.Error("native close began before cancelling socket allowance waits")
			}
			if revoked {
				go func() { closed <- conn.Close() }()
				if _, err := conn.OpenStream(t.Context()); !errors.Is(err, context.Canceled) {
					t.Fatal("revoked source opened a stream", err)
				}
				if _, err := conn.AcceptStream(); !errors.Is(err, context.Canceled) || backend.opens.Load() != 0 {
					t.Fatal("revoked source accepted a stream", err)
				}
			}
			select {
			case err := <-closed:
				t.Fatal("close returned before transport retirement", err)
			default:
			}
			// Send releases the only backend Close, leaving deferred cleanup safe.
			release <- struct{}{}
			select {
			case err := <-closed:
				if !errors.Is(err, ErrRejected) || backend.closes.Load() != 1 {
					t.Fatal("retirement lost the result or closed twice", err)
				}
			case <-time.After(time.Second):
				t.Fatal("close did not join after transport release")
			}
			if err := conn.Close(); !errors.Is(err, ErrRejected) || source.Err() == nil || backend.closes.Load() != 1 {
				t.Fatal("repeated close lost cleanup state", err)
			}
		})
	}
}
