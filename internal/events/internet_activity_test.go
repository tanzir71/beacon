package events

import (
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/links/policy"
)

type activityOwnerFixture struct {
	started chan struct{}
	stopped chan struct{}
	running atomic.Bool
	fail    bool
}

func (a *activityOwnerFixture) Run(ctx context.Context) error {
	a.running.Store(true)
	close(a.started)
	defer func() { a.running.Store(false); close(a.stopped) }()
	if a.fail {
		return errors.New("fixture observation failure")
	}
	<-ctx.Done()
	return nil
}
func (a *activityOwnerFixture) KeepaliveAllowed() bool { return a.running.Load() }

func TestInternetActivityOwnerStartsOnlyWithRunAndJoinsOnEventsStop(t *testing.T) {
	owner := &activityOwnerFixture{started: make(chan struct{}), stopped: make(chan struct{})}
	service := NewService(Options{Identity: newIdentity(t), DatabasePath: filepath.Join(t.TempDir(), "messages.db"), Internet: &InternetOptions{Sources: &emptyInternetSources{}, Transport: internet.New(nil, policy.NewConnectionBudget(), policy.NewTrafficBudget(), func() bool { return true }), Activity: owner}})
	select {
	case <-owner.started:
		t.Fatal("constructor started OS observation")
	default:
	}
	stop := start(t, service)
	if !service.InternetStatus().Supported {
		stop()
		return
	}
	select {
	case <-owner.started:
	case <-time.After(time.Second):
		t.Fatal("Events did not own activity sampling")
	}
	stop()
	select {
	case <-owner.stopped:
	default:
		t.Fatal("Events returned before activity owner joined")
	}
	if owner.KeepaliveAllowed() {
		t.Fatal("stopped invocation retained activity permission")
	}
}

func TestFailedInternetActivityOwnerFailsItsEventsInvocation(t *testing.T) {
	owner := &activityOwnerFixture{started: make(chan struct{}), stopped: make(chan struct{}), fail: true}
	transport := internet.New(nil, policy.NewConnectionBudget(), policy.NewTrafficBudget(), func() bool { return true })
	if !transport.Supported() {
		t.Skip("native direct Internet support is absent")
	}
	service := NewService(Options{Identity: newIdentity(t), DatabasePath: filepath.Join(t.TempDir(), "messages.db"), Internet: &InternetOptions{Sources: &emptyInternetSources{}, Transport: transport, Activity: owner}})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- service.Run(ctx) }()
	select {
	case err := <-done:
		if !errors.Is(err, ErrUnavailable) {
			t.Fatal("unexpected activity failure was lost", err)
		}
	case <-time.After(2 * time.Second):
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
		t.Fatal("failed activity owner did not retire Events")
	}
	if service.Ready() || owner.KeepaliveAllowed() {
		t.Fatal("failed owner retained usable invocation")
	}
}
