package supervisor

import (
	"net"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/sites/app"
)

type shutdownBarrier struct {
	entered chan struct{}
	release chan struct{}
}

func (b *shutdownBarrier) Close() error {
	close(b.entered)
	<-b.release
	return nil
}

func TestCommandPortReservationSurvivesUntilShutdownJoins(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	manager := NewManager(Options{FirstPort: port, LastPort: port})
	replacement := NewManager(Options{FirstPort: port, LastPort: port})
	t.Cleanup(func() {
		if err := replacement.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err := manager.ports.assign("shutdown"); err != nil {
		t.Fatal(err)
	}
	barrier := &shutdownBarrier{entered: make(chan struct{}), release: make(chan struct{})}
	process := newProcess(app.App{Slug: "shutdown"})
	process.logCloser = barrier
	manager.processes["shutdown"] = process
	done := make(chan error, 1)
	go func() { done <- manager.Close() }()
	defer func() {
		close(barrier.release)
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
			if assigned, err := replacement.ports.assign("replacement"); err != nil || assigned != port {
				t.Error("completed shutdown did not release its port", assigned, err)
			}
		case <-time.After(time.Second):
			t.Error("manager shutdown did not join")
		}
	}()
	select {
	case <-barrier.entered:
	case <-time.After(time.Second):
		t.Fatal("process shutdown did not begin")
	}
	if _, err := replacement.ports.assign("replacement"); err == nil {
		t.Fatal("another manager acquired the command port while its owner was still shutting down")
	}
}
