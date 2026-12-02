package links

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestContactsScopeIsLocalRestartableAndNeverAutoVerifies(t *testing.T) {
	owner, other := testIdentity(t), testIdentity(t)
	s := NewContactsService(owner, filepath.Join(t.TempDir(), "contacts.db"))
	remote := NewContactsService(other, filepath.Join(t.TempDir(), "contacts.db"))
	start := func(s *ContactsService) (context.CancelFunc, <-chan error) {
		t.Helper()
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- s.Run(ctx); close(done) }()
		deadline := time.Now().Add(3 * time.Second)
		for !s.Ready() && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		if !s.Ready() {
			cancel()
			t.Fatal("contacts owner not ready")
		}
		return cancel, done
	}
	stop, done := start(s)
	defer func() {
		stop()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	stopRemote, remoteDone := start(remote)
	defer func() {
		stopRemote()
		if err := <-remoteDone; err != nil {
			t.Error(err)
		}
	}()
	invitation, err := remote.CreateInvite(t.Context(), []string{"/ip4/192.168.1.2/tcp/4001/p2p/" + other.PeerID().String()})
	if err != nil || len(invitation.PNG) == 0 {
		t.Fatal("invite image unavailable", err)
	}
	if err := s.Accept(t.Context(), invitation.Text, "Friend"); err != nil {
		t.Fatal(err)
	}
	contacts, err := s.List(t.Context())
	if err != nil || len(contacts) != 1 || contacts[0].VerifiedAt != 0 {
		t.Fatal("automatic verification", contacts, err)
	}
	if err := s.Confirm(t.Context(), contacts[0].PublicKey, "wrong"); err == nil {
		t.Fatal("wrong comparison accepted")
	}
	if err := s.Confirm(t.Context(), contacts[0].PublicKey, contacts[0].SafetyNumber); err != nil {
		t.Fatal(err)
	}
	stop()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := s.List(t.Context()); !errors.Is(err, ErrContactsUnavailable) {
		t.Fatal("stopped owner accepted reads", err)
	}
	stop, done = start(s)
	contacts, err = s.List(t.Context())
	if err != nil || len(contacts) != 1 || contacts[0].VerifiedAt == 0 || contacts[0].Name != "Friend" {
		t.Fatal("restart lost trust", contacts, err)
	}
	if err := remote.Accept(t.Context(), invitation.Text, "Self"); err == nil {
		t.Fatal("own invite accepted")
	}
	if !s.IncomingAllowed(other.NostrPublicKey().Hex()) {
		t.Fatal("service restart lost the current app's explicit choice")
	}
	stop()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	s = NewContactsService(owner, s.path)
	if s.IncomingAllowed(other.NostrPublicKey().Hex()) {
		t.Fatal("new app restored an incoming permission from disk")
	}
	stop, done = start(s)
	contacts, err = s.List(t.Context())
	if err != nil || len(contacts) != 1 || contacts[0].VerifiedAt == 0 {
		t.Fatal("session boundary erased saved contact trust", contacts, err)
	}
	if err := s.Accept(t.Context(), invitation.Text, "Friend"); err != nil {
		t.Fatal(err)
	}
	if !s.IncomingAllowed(other.NostrPublicKey().Hex()) {
		t.Fatal("reaccepting an unchanged invite did not record this session's action")
	}
}
