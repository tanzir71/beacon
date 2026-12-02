// Package lighthouse owns explicit, in-memory lighthouse permission for one app
// session. It does not start a transport or restore permission from a file.
package lighthouse

import (
	"context"
	"slices"
	"sync"

	"github.com/tanzir71/beacon/internal/i18n"
)

// Rendezvous is the implemented signed-record directory role.
const Rendezvous = "rendezvous"

// Observation identifies the permission to offer standard address observation.
const Observation = "observation"

// Relay is permission to forward standard encrypted circuit-relay connections.
const Relay = "relay"

const Mailbox = "mailbox"

// SupportedRole identifies the explicitly implemented lighthouse services.
func SupportedRole(role string) bool {
	return role == Rendezvous || role == Observation || role == Relay || role == Mailbox
}

var (
	// ErrConsent refuses exposure without specific confirmation in this session.
	ErrConsent = i18n.Errorf("lighthouse.errorConsent")
	// ErrRole refuses roles whose services are not implemented.
	ErrRole = i18n.Errorf("lighthouse.errorRole")
	// ErrClosed refuses actions after this app session has ended.
	ErrClosed = i18n.Errorf("lighthouse.errorClosed")
)

// Grant is one immutable permission epoch. Old copies stay revoked when a later
// explicit action enables the role again. Context is independent of the command.
type Grant struct {
	Context    context.Context
	Generation uint64
	Roles      []string
}

// Enabled requires both the supported role and its still-live permission epoch.
func (g Grant) Enabled() bool {
	return len(g.Roles) > 0 && g.Context != nil && g.Context.Err() == nil
}

// Has checks a specific permission without granting the other lighthouse roles.
func (g Grant) Has(role string) bool { return g.Enabled() && slices.Contains(g.Roles, role) }

// Session owns one local choice and its coalesced transport notification.
type Session struct {
	mu      sync.Mutex
	grant   Grant
	cancel  context.CancelFunc
	changed chan struct{}
	closed  bool
}

// NewSession creates no worker, performs no I/O and starts with revoked authority.
func NewSession() *Session {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return &Session{grant: Grant{Context: ctx}, cancel: cancel, changed: make(chan struct{}, 1)}
}

// Capture returns the current immutable epoch without invoking other owners.
func (s *Session) Capture() Grant {
	s.mu.Lock()
	defer s.mu.Unlock()
	grant := s.grant
	grant.Roles = slices.Clone(grant.Roles)
	return grant
}

// Changed wakes the transport owner; it must compare the captured generation.
func (s *Session) Changed() <-chan struct{} { return s.changed }

// Enable records only the specifically confirmed implemented role. The Run
// owner separately installs the handler, admits sockets and reports readiness.
func (s *Session) Enable(ctx context.Context, role string, confirmed bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !SupportedRole(role) {
		return ErrRole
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
	if s.grant.Has(role) {
		return nil
	}
	roles := append(slices.Clone(s.grant.Roles), role)
	slices.Sort(roles)
	s.replace(roles)
	return nil
}

func (s *Session) replace(roles []string) {
	s.cancel()
	owned, cancel := context.WithCancel(context.Background())
	s.grant = Grant{Context: owned, Generation: s.grant.Generation + 1, Roles: roles}
	s.cancel = cancel
	s.notify()
}

// DisableRole withdraws one choice while retaining other choices in this app.
// The old shared native epoch is revoked; the owner joins before rebuilding.
func (s *Session) DisableRole(ctx context.Context, role string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !SupportedRole(role) {
		return ErrRole
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.closed {
		return ErrClosed
	}
	if !s.grant.Has(role) {
		return nil
	}
	roles := slices.DeleteFunc(slices.Clone(s.grant.Roles), func(existing string) bool { return existing == role })
	if len(roles) == 0 {
		s.revoke()
	} else {
		s.replace(roles)
	}
	return nil
}

// Disable revokes the current epoch without performing native cleanup itself.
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
	if !s.grant.Enabled() {
		return nil
	}
	s.revoke()
	return nil
}

// Close permanently ends the app session and revokes all of its permission.
func (s *Session) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	s.revoke()
}

func (s *Session) revoke() {
	s.cancel()
	s.grant.Roles = nil
	s.grant.Generation++
	s.notify()
}

func (s *Session) notify() {
	select {
	case s.changed <- struct{}{}:
	default:
	}
}
