package lighthouse

import (
	"context"
	"errors"
	"testing"
)

func TestRendezvousRequiresSpecificConsentInThisAppSession(t *testing.T) {
	session := NewSession()
	t.Cleanup(session.Close)
	if grant := session.Capture(); grant.Enabled() || grant.Context.Err() == nil {
		t.Fatal("new app session exposed a lighthouse role")
	}
	for _, action := range []struct {
		role      string
		confirmed bool
		want      error
	}{{Rendezvous, false, ErrConsent}, {"relay", true, ErrRole}, {"mailbox", true, ErrRole}, {"observation", true, ErrRole}, {"", true, ErrRole}} {
		if err := session.Enable(t.Context(), action.role, action.confirmed); !errors.Is(err, action.want) {
			t.Fatal("invalid role action accepted", action, err)
		}
		if session.Capture().Enabled() {
			t.Fatal("invalid action changed exposure")
		}
	}
	select {
	case <-session.Changed():
		t.Fatal("refused action scheduled a host restart")
	default:
	}
	request, cancel := context.WithCancel(t.Context())
	if err := session.Enable(request, Rendezvous, true); err != nil {
		t.Fatal(err)
	}
	grant := session.Capture()
	cancel() // The HTTP/CLI request is not the consent's lifetime.
	if !grant.Enabled() || grant.Role != Rendezvous {
		t.Fatal("accepted session permission died with its invocation")
	}
	if err := session.Enable(t.Context(), Rendezvous, true); err != nil {
		t.Fatal(err)
	}
	if repeated := session.Capture(); repeated.Generation != grant.Generation || repeated.Context != grant.Context {
		t.Fatal("repeated acceptance extended/replaced live authority")
	}
	if err := session.Disable(t.Context()); err != nil || grant.Context.Err() == nil || session.Capture().Enabled() {
		t.Fatal("stopping did not revoke the exact live role", err)
	}
	if err := session.Enable(t.Context(), Rendezvous, true); err != nil {
		t.Fatal(err)
	}
	if next := session.Capture(); !next.Enabled() || next.Generation <= grant.Generation || grant.Context.Err() == nil {
		t.Fatal("a later action revived old role authority")
	}
	session.Close()
	if session.Capture().Enabled() {
		t.Fatal("quitting preserved public exposure")
	}
	if err := session.Enable(t.Context(), Rendezvous, true); !errors.Is(err, ErrClosed) {
		t.Fatal("closed owner accepted new permission", err)
	}
	fresh := NewSession()
	defer fresh.Close()
	if fresh.Capture().Enabled() {
		t.Fatal("a fresh app restored a previous session's role")
	}
}

func TestCanceledRoleActionDoesNotChangePermissionOrScheduleWork(t *testing.T) {
	session := NewSession()
	defer session.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := session.Enable(ctx, Rendezvous, true); !errors.Is(err, context.Canceled) || session.Capture().Enabled() {
		t.Fatal("canceled action granted exposure", err)
	}
	if err := session.Enable(t.Context(), Rendezvous, true); err != nil {
		t.Fatal(err)
	}
	<-session.Changed()
	grant := session.Capture()
	if err := session.Disable(ctx); !errors.Is(err, context.Canceled) || !grant.Enabled() {
		t.Fatal("canceled action revoked another invocation's permission", err)
	}
	select {
	case <-session.Changed():
		t.Fatal("canceled action scheduled work")
	default:
	}
}
