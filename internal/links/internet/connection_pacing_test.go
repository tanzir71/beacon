package internet

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestStreamingReadAlreadyWaitingForBytesCanUseNewExchangeCredit(t *testing.T) {
	conn, remote, cancel, release := streamingPipe(t)
	release(policy.Internet().SocketBytesMinute)
	credit, _, _ := conn.client.owner.traffic.ReserveCreditOrWait(policy.Internet().SocketBytesMinute)
	if credit == nil {
		t.Fatal("credit fixture refused")
	}
	defer credit.Close()
	done := make(chan error, 2)
	var workers sync.WaitGroup
	workers.Go(func() { _, err := conn.Read(make([]byte, 1024)); done <- err })
	workers.Go(func() { _, err := remote.Write([]byte{'x'}); done <- err })
	t.Cleanup(func() { cancel(); _ = conn.Close(); _ = remote.Close(); workers.Wait() })
	until := time.Now().Add(time.Second)
	for {
		conn.readDeadline.mu.Lock()
		waiting := conn.readDeadline.changed != nil
		conn.readDeadline.mu.Unlock()
		if waiting {
			break
		}
		if time.Now().After(until) {
			t.Fatal("socket did not enter admission wait")
		}
		time.Sleep(time.Millisecond)
	}
	conn.client.mu.Lock()
	conn.client.credit = credit
	conn.client.mu.Unlock()
	// A deadline update wakes the existing wait without returning any budget.
	// It must now use its already-funded exchange instead of waiting for refill.
	if err := conn.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal("funded reply still waited on the exhausted raw budget", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("funded socket work did not complete")
		}
	}
}

func streamingPipe(t *testing.T) (*guardedConn, net.Conn, context.CancelFunc, func(int)) {
	t.Helper()
	traffic := policy.NewTrafficBudget()
	refund, ok := traffic.Reserve(policy.Internet().SocketBytesMinute)
	if !ok {
		t.Fatal("initial reservation")
	}
	connections := policy.NewConnectionBudget()
	release, ok := connections.Acquire(policy.InternetConnection)
	if !ok {
		t.Fatal("initial socket")
	}
	ctx, cancel := context.WithCancel(t.Context())
	transport := New(nil, connections, traffic, func() bool { return true })
	client := &Client{owner: transport, ctx: ctx, cancel: cancel, conns: make(map[*guardedConn]struct{})}
	// Models the existing hook reached only after a fully verified WS handshake.
	client.succeeded.Store(true)
	local, remote := net.Pipe()
	lease, stopLease := context.WithCancel(ctx)
	conn := &guardedConn{Conn: local, client: client, ctx: lease, cancel: stopLease, release: release}
	client.conns[conn] = struct{}{}
	t.Cleanup(func() { cancel(); _ = conn.Close(); _ = remote.Close() })
	return conn, remote, cancel, refund
}

func TestStreamingBudgetWaitDoesNotReadOrReleaseSocketBeforeRefund(t *testing.T) {
	conn, remote, _, refund := streamingPipe(t)
	readDone, writeDone := make(chan error, 1), make(chan error, 1)
	go func() {
		packet := make([]byte, 1)
		n, err := conn.Read(packet)
		if err == nil && (n != 1 || packet[0] != 'x') {
			err = ErrAdmission
		}
		readDone <- err
	}()
	go func() { _, err := remote.Write([]byte{'x'}); writeDone <- err }()
	select {
	case err := <-readDone:
		t.Fatal("exhausted verified stream read or disconnected", err)
	case err := <-writeDone:
		t.Fatal("backend read bypassed byte admission", err)
	case <-time.After(40 * time.Millisecond):
	}
	if conn.client.owner.connections.Snapshot().Internet != 1 {
		t.Fatal("waiting work released its live backend slot")
	}
	refund(policy.Internet().SocketBytesMinute)
	for _, done := range []<-chan error{readDone, writeDone} {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(time.Second):
			t.Fatal("refund did not resume bounded socket work")
		}
	}
}

func TestStreamingBudgetWaitHonorsChangedReadWriteAndCombinedDeadlines(t *testing.T) {
	for _, direction := range []string{"read", "write", "both"} {
		t.Run(direction, func(t *testing.T) {
			conn, remote, _, refund := streamingPipe(t)
			done := make(chan error, 1)
			go func() {
				if direction == "write" {
					_, err := conn.Write([]byte{'x'})
					done <- err
				} else {
					_, err := conn.Read(make([]byte, 1))
					done <- err
				}
			}()
			expired := time.Now().Add(-time.Second)
			var err error
			switch direction {
			case "read":
				err = conn.SetReadDeadline(expired)
			case "write":
				err = conn.SetWriteDeadline(expired)
			default:
				err = conn.SetDeadline(expired)
			}
			if err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				if !errors.Is(err, os.ErrDeadlineExceeded) {
					t.Fatal("waiting socket ignored its changed deadline", err)
				}
			case <-time.After(time.Second):
				t.Fatal("deadline did not interrupt allowance wait")
			}
			if err := conn.SetDeadline(time.Time{}); err != nil {
				t.Fatal(err)
			}
			refund(policy.Internet().SocketBytesMinute)
			go func() { _, err := conn.Read(make([]byte, 1)); done <- err }()
			if _, err := remote.Write([]byte{'x'}); err != nil {
				t.Fatal("cleared deadline did not restore the existing socket", err)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestStreamingBudgetWaitCancellationJoinsBackendAndReleasesOnce(t *testing.T) {
	conn, remote, cancel, _ := streamingPipe(t)
	done := make(chan error, 1)
	go func() { _, err := conn.Read(make([]byte, 1)); done <- err }()
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("cancelled allowance wait succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("source cancellation did not join waiting I/O")
	}
	if conn.client.owner.connections.Snapshot().Total != 0 {
		t.Fatal("waiting cancellation retained a socket slot")
	}
	if _, err := remote.Write([]byte{'x'}); err == nil {
		t.Fatal("waiting cancellation left the backend open")
	}
	_ = conn.Close()
}

func TestStreamingBudgetWaitKeepsReadAndWriteDeadlinesIndependent(t *testing.T) {
	for _, direction := range []string{"read", "write"} {
		t.Run(direction, func(t *testing.T) {
			conn, remote, _, refund := streamingPipe(t)
			done := make(chan error, 1)
			var err error
			if direction == "read" {
				err = conn.SetWriteDeadline(time.Now().Add(-time.Second))
				go func() { _, err := conn.Read(make([]byte, 1)); done <- err }()
			} else {
				err = conn.SetReadDeadline(time.Now().Add(-time.Second))
				go func() { _, err := conn.Write([]byte{'x'}); done <- err }()
			}
			if err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				t.Fatal("opposite direction deadline interrupted this wait", err)
			case <-time.After(40 * time.Millisecond):
			}
			refund(policy.Internet().SocketBytesMinute)
			if err := remote.SetDeadline(time.Now().Add(time.Second)); err != nil {
				t.Fatal(err)
			}
			if direction == "read" {
				_, err = remote.Write([]byte{'x'})
			} else {
				_, err = remote.Read(make([]byte, 1))
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestStreamingBudgetResumesOnlyAfterActualConservativeWindow(t *testing.T) {
	conn, remote, _, refund := streamingPipe(t)
	refund(policy.Internet().SocketBytesMinute)
	if err := conn.SetDeadline(time.Now().Add(66 * time.Second)); err != nil {
		t.Fatal(err)
	}
	spentAt := time.Now()
	drained := make(chan error, 1)
	go func() {
		_, err := io.CopyN(io.Discard, remote, int64(policy.Internet().SocketBytesMinute))
		drained <- err
	}()
	if n, err := conn.Write(bytes.Repeat([]byte{'x'}, policy.Internet().SocketBytesMinute)); err != nil || n != policy.Internet().SocketBytesMinute {
		t.Fatal("actual stream did not fill its original allowance", n, err)
	}
	if err := <-drained; err != nil {
		t.Fatal(err)
	}
	go func() { _, err := remote.Write([]byte{'y'}); drained <- err }()
	packet := make([]byte, 1)
	if n, err := conn.Read(packet); err != nil || n != 1 || packet[0] != 'y' {
		t.Fatal("bounded stream could not continue after its real window", n, err)
	}
	if elapsed := time.Since(spentAt); elapsed < 60*time.Second {
		t.Fatal("stream refilled before the unchanged conservative window", elapsed)
	}
	if err := <-drained; err != nil {
		t.Fatal(err)
	}
	if conn.client.owner.connections.Snapshot().Internet != 1 {
		t.Fatal("window wait redialled or abandoned its actual socket")
	}
}
