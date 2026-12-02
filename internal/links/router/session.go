// Package router owns explicit session permission and bounded local gateway
// control. Permission alone neither opens a socket nor changes a router.
package router

import (
	"context"
	"sync"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
)

var (
	ErrConsent     = i18n.Errorf("router.errorConsent")
	ErrClosed      = i18n.Errorf("router.errorClosed")
	ErrUnavailable = i18n.Errorf("router.errorUnavailable")
	ErrResponse    = i18n.Errorf("router.errorResponse")
)

type Grant struct {
	Context    context.Context
	Generation uint64
}

func (g Grant) Enabled() bool { return g.Context != nil && g.Context.Err() == nil }

func (g Grant) operation(ctx context.Context, limit time.Duration) (context.Context, context.CancelFunc, error) {
	if !g.Enabled() {
		return nil, nil, ErrConsent
	}
	op, cancel := context.WithTimeout(ctx, limit)
	stop := context.AfterFunc(g.Context, cancel)
	if op.Err() != nil || !g.Enabled() {
		stop()
		cancel()
		return nil, nil, ErrClosed
	}
	return op, func() { stop(); cancel() }, nil
}

type Session struct {
	mu      sync.Mutex
	grant   Grant
	cancel  context.CancelFunc
	changed chan struct{}
	closed  bool
}

func NewSession() *Session {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return &Session{grant: Grant{Context: ctx}, cancel: cancel, changed: make(chan struct{}, 1)}
}

func (s *Session) Capture() Grant           { s.mu.Lock(); defer s.mu.Unlock(); return s.grant }
func (s *Session) Changed() <-chan struct{} { return s.changed }

func (s *Session) Enable(ctx context.Context, confirmed bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !confirmed {
		return ErrConsent
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.closed {
		return ErrClosed
	}
	if s.grant.Enabled() {
		return nil
	}
	s.cancel()
	permission, cancel := context.WithCancel(context.Background())
	s.grant = Grant{Context: permission, Generation: s.grant.Generation + 1}
	s.cancel = cancel
	s.notify()
	return nil
}

func (s *Session) Disable(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.closed {
		return ErrClosed
	}
	if s.grant.Enabled() {
		s.cancel()
		s.grant.Generation++
		s.notify()
	}
	return nil
}

func (s *Session) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	s.cancel()
	s.grant.Generation++
	s.notify()
}

func (s *Session) notify() {
	select {
	case s.changed <- struct{}{}:
	default:
	}
}
