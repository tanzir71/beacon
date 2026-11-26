package internet

import (
	"context"
	"net"
	"testing"

	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestSocketPayloadBudgetFailsClosedAndReleasesActualBackend(t *testing.T) {
	traffic := policy.NewTrafficBudget()
	if _, ok := traffic.Reserve(policy.Internet().SocketBytesMinute); !ok {
		t.Fatal("test budget reservation failed")
	}
	connections := policy.NewConnectionBudget()
	release, ok := connections.Acquire(policy.InternetConnection)
	if !ok {
		t.Fatal("test connection reservation failed")
	}
	parent, cancel := context.WithCancel(t.Context())
	defer cancel()
	transport := New(nil, connections, traffic, func() bool { return true })
	client := &Client{owner: transport, ctx: parent, cancel: cancel, conns: make(map[*guardedConn]struct{})}
	local, remote := net.Pipe()
	defer func() { _ = remote.Close() }()
	lease, cancelLease := context.WithCancel(parent)
	conn := &guardedConn{Conn: local, client: client, ctx: lease, cancel: cancelLease, release: release}
	client.conns[conn] = struct{}{}
	if _, err := conn.Read(make([]byte, 1)); err == nil {
		t.Fatal("exhausted shared budget still read")
	}
	if counts := connections.Snapshot(); counts.Total != 0 {
		t.Fatal("exhausted socket retained slot", counts)
	}
	if _, err := remote.Write([]byte("blocked")); err == nil {
		t.Fatal("byte admission only released the counter, leaving the backend open")
	}
}
