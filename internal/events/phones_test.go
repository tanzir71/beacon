package events

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPhoneSessionStoreSmoke(t *testing.T) {
	host := newIdentity(t)
	s := NewService(Options{Identity: host, DatabasePath: filepath.Join(t.TempDir(), "events.db")})
	stop := start(t, s)
	invite, err := s.IssuePhoneInvite(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if invite.ExpiresAt > time.Now().Add(PhoneJoinLifetime).Unix() || invite.ExpiresAt < time.Now().Add(PhoneJoinLifetime-time.Second).Unix() {
		t.Fatal("join deadline")
	}
	if _, err := s.JoinPhone(t.Context(), invite.Token, "\n"); !errors.Is(err, ErrPhoneName) {
		t.Fatal("invalid name", err)
	}
	// Competing claims create exactly one key/session and consume the capability
	// only when the complete durable transaction succeeds.
	type result struct {
		session PhoneSession
		err     error
	}
	claimed := make(chan result, 2)
	for i := 0; i < 2; i++ {
		go func() {
			value, err := s.JoinPhone(t.Context(), invite.Token, "Phone smoke private name one")
			claimed <- result{value, err}
		}()
	}
	var first PhoneSession
	successes := 0
	for i := 0; i < 2; i++ {
		value := <-claimed
		if value.err == nil {
			successes++
			first = value.session
		} else if !errors.Is(value.err, ErrPhoneInvite) {
			t.Fatal(value.err)
		}
	}
	if successes != 1 || first.Guest.PublicKey == host.NostrPublicKey().Hex() || first.Credential == "" {
		t.Fatal("single-use distinct identity")
	}
	secondInvite, err := s.IssuePhoneInvite(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.JoinPhone(t.Context(), secondInvite.Token, "Phone smoke private name two")
	if err != nil || second.Guest.PublicKey == first.Guest.PublicKey {
		t.Fatal("separate phone identity", err)
	}
	for _, session := range []PhoneSession{first, second} {
		actual, err := s.PhoneSession(t.Context(), session.Credential)
		if err != nil || actual.Guest != session.Guest || actual.Credential != "" {
			t.Fatal("own session", err)
		}
		if _, err := s.AuthorizePhoneMutation(t.Context(), session.Credential, session.CSRFToken); err != nil {
			t.Fatal(err)
		}
		wrong := first.CSRFToken
		if session.Guest.PublicKey == first.Guest.PublicKey {
			wrong = second.CSRFToken
		}
		if _, err := s.AuthorizePhoneMutation(t.Context(), session.Credential, wrong); !errors.Is(err, ErrPhoneSession) {
			t.Fatal("another phone's CSRF authorized mutation", err)
		}
		wire, err := json.Marshal(session)
		if err != nil || strings.Contains(string(wire), session.Credential) || strings.Contains(string(wire), "secret") {
			t.Fatal("public session serialized a signing/session secret", err)
		}
	}
	s.mu.Lock()
	a := s.active
	s.mu.Unlock()
	var keyCipher, sessionCipher string
	if err := a.db.QueryRowContext(t.Context(), "SELECT record FROM phone_guests WHERE public=?", first.Guest.PublicKey).Scan(&keyCipher); err != nil {
		t.Fatal(err)
	}
	digest, _ := phoneDigest(first.Credential)
	if err := a.db.QueryRowContext(t.Context(), "SELECT record FROM phone_sessions WHERE digest=?", digest).Scan(&sessionCipher); err != nil {
		t.Fatal(err)
	}
	key, id, err := s.decodePhoneKey(t.Context(), first.Guest.PublicKey, keyCipher)
	if err != nil || id.NostrPublicKey().Hex() != first.Guest.PublicKey {
		t.Fatal("host cannot recover its guest's signing key", err)
	}
	if strings.Contains(keyCipher, key.Secret) || strings.Contains(keyCipher, first.Guest.Name) || strings.Contains(sessionCipher, first.Credential) || strings.Contains(sessionCipher, first.CSRFToken) {
		t.Fatal("plaintext persisted")
	}
	// A row-index substitution cannot change the authenticated acting identity.
	if _, err := a.db.ExecContext(t.Context(), "UPDATE phone_sessions SET guest=? WHERE digest=?", second.Guest.PublicKey, digest); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PhoneSession(t.Context(), first.Credential); !errors.Is(err, ErrStore) {
		t.Fatal("tampered index selected another guest", err)
	}
	if _, err := a.db.ExecContext(t.Context(), "UPDATE phone_sessions SET guest=? WHERE digest=?", first.Guest.PublicKey, digest); err != nil {
		t.Fatal(err)
	}
	var expired phoneSessionRecord
	if err := s.decryptPhone(t.Context(), sessionCipher, &expired); err != nil {
		t.Fatal(err)
	}
	expired.CreatedAt = time.Now().Add(-PhoneSessionLifetime - time.Second).Unix()
	expired.ExpiresAt = expired.CreatedAt + int64(PhoneSessionLifetime/time.Second)
	expiredCipher, err := s.encryptPhone(t.Context(), expired)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.ExecContext(t.Context(), "UPDATE phone_sessions SET expires=?,record=? WHERE digest=?", expired.ExpiresAt, expiredCipher, digest); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PhoneSession(t.Context(), first.Credential); !errors.Is(err, ErrPhoneSession) {
		t.Fatal("expired session authorized access", err)
	}
	if _, err := a.db.ExecContext(t.Context(), "UPDATE phone_sessions SET expires=?,record=? WHERE digest=?", first.ExpiresAt, sessionCipher, digest); err != nil {
		t.Fatal(err)
	}
	pending, err := s.IssuePhoneInvite(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	stop()
	stop = start(t, s)
	defer stop()
	if _, err := s.JoinPhone(t.Context(), pending.Token, "Stale pending invite"); !errors.Is(err, ErrPhoneInvite) {
		t.Fatal("prior Run's join authority survived", err)
	}
	if current, err := s.PhoneSession(t.Context(), first.Credential); err != nil || current.Guest != first.Guest {
		t.Fatal("joined phone identity/session did not reopen", err)
	}
	if err := s.RevokePhoneGuestSessions(t.Context(), first.Guest.PublicKey); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PhoneSession(t.Context(), first.Credential); !errors.Is(err, ErrPhoneSession) {
		t.Fatal("revoked guest retained access", err)
	}
	if _, err := s.PhoneSession(t.Context(), second.Credential); err != nil {
		t.Fatal("revoking one phone affected another", err)
	}
	if err := s.RevokePhoneSession(t.Context(), second.Credential, second.CSRFToken); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PhoneSession(t.Context(), second.Credential); !errors.Is(err, ErrPhoneSession) {
		t.Fatal("logout retained access", err)
	}
	guests, err := s.PhoneGuests(t.Context())
	if err != nil || len(guests) != 2 {
		t.Fatal("revocation erased retained key identity", err)
	}
}

func TestPhoneInviteExpiryAndBoundsSmoke(t *testing.T) {
	s := NewService(Options{Identity: newIdentity(t), DatabasePath: filepath.Join(t.TempDir(), "events.db")})
	stop := start(t, s)
	defer stop()
	invite, err := s.issuePhoneInvite(t.Context(), time.Now().Add(-PhoneJoinLifetime))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.JoinPhone(t.Context(), invite.Token, "Expired phone"); !errors.Is(err, ErrPhoneInvite) {
		t.Fatal("expired QR accepted", err)
	}
	for i := 0; i < MaxPhoneInvites; i++ {
		if _, err := s.IssuePhoneInvite(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.IssuePhoneInvite(t.Context()); !errors.Is(err, ErrPhoneFull) {
		t.Fatal("pending invitation bound widened", err)
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.IssuePhoneInvite(cancelled); err == nil {
		t.Fatal("cancelled operation created join authority")
	}
}
