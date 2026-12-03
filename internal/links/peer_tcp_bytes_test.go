package links

import (
	"context"
	"errors"
	"net"
	"os"
	"sync/atomic"
	"testing"
	"time"

	manet "github.com/multiformats/go-multiaddr/net"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestPeerTCPDialPreservesSDKNativeSocketOptionsBeforeUpgrade(t *testing.T) {
	ip := localOffLinkIPv4(t)
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp4", net.JoinHostPort(ip.String(), "0"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	address, err := manet.FromNetAddr(listener.Addr())
	if err != nil {
		t.Fatal(err)
	}
	g := &lanGater{allowWAN: func() bool { return true }, traffic: policy.NewTrafficBudget()}
	// Use the current signed-source path, rather than a partial synthetic session
	// whose nil lease no longer satisfies the native handoff's current check.
	remote := loopbackService(t, "tcp", nil)
	now := time.Now()
	wire := routeRecord(t, remote, []string{address.String() + "/p2p/" + remote.opts.Identity.PeerID().String()}, now)
	receipt := reserveProvenanceRecord(t, wire, now)
	info, _, _, err := recordIntroduction(wire, now)
	if err != nil {
		t.Fatal(err)
	}
	revoke, err := g.authorize(t.Context(), info, dialSignedRecord, wire, receipt)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(revoke)
	lease, err := g.authorization(info.ID, address)
	if err != nil {
		t.Fatal(err)
	}
	session, err := g.registerPeerDial(t.Context(), info.ID, address, lease)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(session.release)
	raw, err := (&peerTCPDialer{g: g, address: address}).DialContext(context.WithValue(t.Context(), peerDialKey{}, session), "tcp4", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	wrapped, err := manet.WrapNetConn(raw)
	if err != nil {
		t.Fatal(err)
	}
	options, ok := wrapped.(interface {
		SetKeepAlive(bool) error
		SetKeepAlivePeriod(time.Duration) error
		SetLinger(int) error
	})
	if !ok {
		t.Fatal("SDK's multiaddr wrapping hid TCP keepalive and linger options")
	}
	if err := options.SetKeepAlive(true); err != nil {
		t.Fatal(err)
	}
	if err := options.SetKeepAlivePeriod(30 * time.Second); err != nil {
		t.Fatal(err)
	}
	if err := options.SetLinger(0); err != nil {
		t.Fatal(err)
	}
}

type countedPeerSocket struct {
	net.Conn
	calls atomic.Int32
}

func (c *countedPeerSocket) Read([]byte) (int, error) {
	c.calls.Add(1)
	return 0, ErrRejected
}

func (c *countedPeerSocket) Write([]byte) (int, error) {
	c.calls.Add(1)
	return 0, ErrRejected
}

func TestPeerTCPSocketSharesBudgetBeforeNativeIO(t *testing.T) {
	local, remote := net.Pipe()
	defer func() { _ = remote.Close() }()
	native := &countedPeerSocket{Conn: local}
	budget := policy.NewTrafficBudget()
	guard, err := newPeerTCPConn(t.Context(), native, budget, func() bool { return false }, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = guard.Close() }()
	refund, ok := budget.Reserve(policy.Internet().SocketBytesMinute)
	if !ok {
		t.Fatal("could not occupy shared allowance")
	}
	for _, operation := range []func([]byte) (int, error){guard.Read, guard.Write} {
		if _, err := operation([]byte("encrypted handshake")); !errors.Is(err, ErrBusy) || native.calls.Load() != 0 {
			t.Fatal("peer handshake escaped another owner's reserved budget", err)
		}
	}
	refund(policy.Internet().SocketBytesMinute)
	if _, err := guard.Write([]byte("encrypted handshake")); !errors.Is(err, ErrRejected) || native.calls.Load() != 1 {
		t.Fatal("returned shared allowance did not reach native I/O", err)
	}
}

func TestPeerTCPByteWaitHonorsDeadlineChangesAndSourceCancellation(t *testing.T) {
	for _, action := range []string{"deadline", "source"} {
		t.Run(action, func(t *testing.T) {
			local, remote := net.Pipe()
			defer func() { _ = remote.Close() }()
			budget := policy.NewTrafficBudget()
			refund, ok := budget.Reserve(policy.Internet().SocketBytesMinute)
			if !ok {
				t.Fatal("could not occupy shared allowance")
			}
			defer refund(policy.Internet().SocketBytesMinute)
			source, stopSource := context.WithCancel(t.Context())
			defer stopSource()
			guard, err := newPeerTCPConn(source, local, budget, func() bool { return true }, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = guard.Close() }()
			done := make(chan error, 1)
			go func() { _, err := guard.Write([]byte("paced ciphertext")); done <- err }()
			if action == "deadline" {
				if err := guard.SetWriteDeadline(time.Now().Add(20 * time.Millisecond)); err != nil {
					t.Fatal(err)
				}
			} else {
				stopSource()
			}
			select {
			case err := <-done:
				want := error(context.Canceled)
				if action == "deadline" {
					want = os.ErrDeadlineExceeded
				}
				if !errors.Is(err, want) {
					t.Fatal("socket allowance wait lost cancellation/deadline", err)
				}
			case <-time.After(time.Second):
				t.Fatal("socket allowance wait did not join")
			}
		})
	}
}
