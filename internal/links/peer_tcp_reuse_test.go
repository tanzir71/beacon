package links

import (
	"bytes"
	"context"
	"io"
	"net"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/p2p/transport/tcpreuse"
	manet "github.com/multiformats/go-multiaddr/net"
)

func TestGuardedTCPListeningPortReuseSmoke(t *testing.T) {
	if !tcpreuse.ReuseportIsAvailable() {
		t.Skip("maintained SDK reports port reuse disabled or unavailable")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	service := loopbackService(t, "tcp", nil)
	service.opts.AllowWAN = func() bool { return true }
	startTestService(t, service)
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	done := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err == nil {
			_ = conn.SetDeadline(time.Now().Add(time.Second))
			_, err = io.CopyN(conn, conn, 4)
			_ = conn.Close()
		}
		done <- err
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	address, err := manet.FromNetAddr(listener.Addr())
	if err != nil {
		t.Fatal(err)
	}
	dialer, err := service.scope.gater.tcpDialerForAddress(address)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := dialer.DialContext(ctx, "tcp4", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	listening := service.scope.h.Network().ListenAddresses()[0]
	expected, err := manet.ToNetAddr(listening)
	if err != nil || conn.LocalAddr().String() != expected.String() {
		t.Fatal("outgoing TCP did not use this Run's actual listening endpoint", conn.LocalAddr(), expected, err)
	}
	if _, ok := conn.(*net.TCPConn); !ok {
		t.Fatal("reuse hid native socket options from the maintained transport")
	}
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	var reply [4]byte
	if _, err := io.ReadFull(conn, reply[:]); err != nil || !bytes.Equal(reply[:], []byte("ping")) {
		t.Fatal("reused native socket did not carry data", reply, err)
	}
}
