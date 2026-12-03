package events

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
)

// MailboxHostedClaims supplies current public phone delegations. It holds no
// offline slot and serializes no key/name/session. Only this invocation's held
// keys can authorize the native mailbox client to fetch for those identities.
func (s *Service) MailboxHostedClaims(ctx context.Context, recipients []string) ([]byte, error) {
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	codecs, err := s.offlinePhoneCodecs(ctx, a, a.db)
	if err != nil {
		return nil, err
	}
	return s.mailboxClaimsFor(ctx, codecs, recipients)
}

func (s *Service) mailboxClaimsFor(ctx context.Context, codecs map[string]*Service, recipients []string) ([]byte, error) {
	keys := slices.Clone(recipients)
	if len(keys) > policy.Exchange().RecordsPerFrame {
		return nil, ErrMailboxPacket
	}
	if len(keys) == 0 {
		return nil, nil
	}
	slices.Sort(keys)
	set := offlineHostedSet{Version: 1}
	for index, public := range keys {
		if codecs[public] == nil || codecs[public] == s || index > 0 && public == keys[index-1] {
			return nil, ErrMailboxPacket
		}
		event, err := s.hostedPhoneClaim(ctx, codecs[public].options.Identity)
		if err != nil {
			return nil, err
		}
		set.Claims = append(set.Claims, event)
	}
	wire, err := json.Marshal(set)
	if err != nil || len(wire) > MaxOfflineHostedBytes {
		return nil, ErrStore
	}
	return wire, ctx.Err()
}

// The secured native connection supplies host. A caller cannot select a phone
// merely by naming its key: every additional recipient signs that exact host.
// Expired historical routing hints grant no mailbox read/delete permission.
func (s *Service) mailboxHostedMembers(ctx context.Context, host string, wire []byte) (map[string]bool, error) {
	if !canonicalPublic(host) || len(wire) == 0 || len(wire) > MaxOfflineHostedBytes {
		return nil, ErrMailboxPacket
	}
	var set offlineHostedSet
	if json.Unmarshal(wire, &set) != nil || set.Version != 1 || len(set.Claims) == 0 || len(set.Claims) > policy.Exchange().RecordsPerFrame {
		return nil, ErrMailboxPacket
	}
	canonical, err := json.Marshal(set)
	if err != nil || !bytes.Equal(canonical, wire) {
		return nil, ErrMailboxPacket
	}
	members := map[string]bool{host: true}
	previous := ""
	now := time.Now()
	for _, event := range set.Claims {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		public := event.PubKey.Hex()
		if public <= previous {
			return nil, ErrMailboxPacket
		}
		previous = public
		if _, err := s.verifyHostedClaim(event, public, host, now); err != nil {
			return nil, ErrMailboxPacket
		}
		members[public] = true
	}
	return members, nil
}

func (s *Service) HostedMailboxPage(ctx context.Context, securedHost string, claims []byte, after string) (policy.MailboxPage, error) {
	members, err := s.mailboxHostedMembers(ctx, securedHost, claims)
	if err != nil {
		return policy.MailboxPage{}, err
	}
	keys := make([]string, 0, len(members))
	for public := range members {
		keys = append(keys, public)
	}
	slices.Sort(keys)
	return s.mailboxPageFor(ctx, keys, after)
}

func (s *Service) DeleteHostedMailbox(ctx context.Context, securedHost string, claims []byte, items []policy.MailboxDelete) error {
	members, err := s.mailboxHostedMembers(ctx, securedHost, claims)
	if err != nil {
		return err
	}
	if len(items) == 0 || len(items) > policy.MailboxPageEvents {
		return ErrMailboxPacket
	}
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		if !members[item.Recipient] || !canonicalEventID(item.Event) || seen[item.Event] {
			return ErrMailboxPacket
		}
		seen[item.Event] = true
	}
	a, ctx, release, err := s.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, item := range items {
		if _, err := tx.ExecContext(ctx, "DELETE FROM mailbox_events WHERE recipient=? AND id=?", item.Recipient, item.Event); err != nil {
			return err
		}
	}
	return tx.Commit()
}
