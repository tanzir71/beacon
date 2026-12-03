package events

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func joinMessagePhone(t *testing.T, s *Service, name string) PhoneSession {
	t.Helper()
	invite, err := s.IssuePhoneInvite(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	session, err := s.JoinPhone(t.Context(), invite.Token, name)
	if err != nil {
		t.Fatal(err)
	}
	return session
}

func TestPhoneMessagesRoundTripSmoke(t *testing.T) {
	host := newIdentity(t)
	s := NewService(Options{Identity: host, DatabasePath: filepath.Join(t.TempDir(), "events.db")})
	stop := start(t, s)
	first, second := joinMessagePhone(t, s, "First phone"), joinMessagePhone(t, s, "Second phone")
	to := host.NostrPublicKey().Hex()
	if _, err := s.PhoneSend(t.Context(), first.Credential, second.CSRFToken, to, "forged"); !errors.Is(err, ErrPhoneSession) {
		t.Fatal("cross-session mutation", err)
	}
	message, err := s.PhoneSend(t.Context(), first.Credential, first.CSRFToken, to, "phone smoke private original")
	if err != nil || message.From != first.Guest.PublicKey || message.Status != "queued" {
		t.Fatal("phone signer", message, err)
	}
	eventually(t, func() bool {
		list, err := s.PhoneMessages(t.Context(), first.Credential, to)
		return err == nil && len(list) == 1 && list[0].Status == "delivered" && list[0].FirstPath == PathComputer && len(list[0].Receipts) == 1
	})
	root, err := s.Messages(t.Context(), first.Guest.PublicKey)
	if err != nil || len(root) != 1 || root[0].From != first.Guest.PublicKey || root[0].Body != message.Body {
		t.Fatal("host received", root, err)
	}
	if list, err := s.PhoneMessages(t.Context(), second.Credential, to); err != nil || len(list) != 0 {
		t.Fatal("phone isolation", list, err)
	}
	if _, err := s.Send(t.Context(), first.Guest.PublicKey, "host smoke reply"); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool {
		list, err := s.PhoneMessages(t.Context(), first.Credential, to)
		return err == nil && len(list) == 2 && slices.ContainsFunc(list, func(m Message) bool { return m.Body == "host smoke reply" && m.From == to })
	})
	if _, err := s.PhoneSend(t.Context(), first.Credential, first.CSRFToken, second.Guest.PublicKey, "private phone to phone"); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool {
		list, err := s.PhoneMessages(t.Context(), second.Credential, first.Guest.PublicKey)
		return err == nil && len(list) == 1 && list[0].Body == "private phone to phone"
	})
	if list, err := s.Messages(t.Context(), second.Guest.PublicKey); err != nil || len(list) != 0 {
		t.Fatal("guest chat leaked into desktop inbox", list, err)
	}
	unknown := newIdentity(t).NostrPublicKey().Hex()
	if _, err := s.PhoneSend(t.Context(), first.Credential, first.CSRFToken, unknown, "offline private original"); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool {
		a, ctx, release, err := s.acquire(t.Context())
		if err != nil {
			return false
		}
		defer release()
		var pending int
		err = a.db.QueryRowContext(ctx, `SELECT (SELECT coalesce(sum(pending),0) FROM receipt_outbox)+(SELECT coalesce(sum(pending),0) FROM receipt_completions)+(SELECT coalesce(sum(receipt_pending+completion_pending),0) FROM phone_messages)`).Scan(&pending)
		return err == nil && pending == 0
	})
	// The real encrypted store reopens with the same identities, proofs and
	// unexhausted offline work. No per-phone DB/worker substitutes for Run.
	stop()
	start(t, s)
	list, err := s.PhoneMessages(t.Context(), first.Credential, to)
	if err != nil || len(list) != 2 || list[0].Status != "delivered" {
		t.Fatal("reopened conversation", list, err)
	}
	list, err = s.PhoneMessages(t.Context(), first.Credential, unknown)
	if err != nil || len(list) != 1 || list[0].Status != "queued" {
		t.Fatal("offline queue", list, err)
	}
	a, ctx, release, err := s.acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	rows, err := a.db.QueryContext(ctx, "SELECT record,receipt,completion FROM phone_messages")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var record, receipt, completion string
		if err := rows.Scan(&record, &receipt, &completion); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(record+receipt+completion, "private") {
			t.Fatal("plaintext phone record")
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}
