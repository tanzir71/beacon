package events

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/links/policy"
)

// Four sources remain four source clocks. At most eight phone authorizations
// share each RPC, rotating bounded cursors while preserving the desktop member.
// One source retains only its existing single page of committed cleanup IDs.
func (s *Service) recoverHostedMailbox(ctx context.Context, a *invocation, source MailboxSource, state *mailboxRecoveryState, now time.Time) bool {
	codecs, err := s.offlinePhoneCodecs(ctx, a, a.db)
	if err != nil {
		return true
	}
	phones := make([]string, 0, len(codecs)-1)
	for public, codec := range codecs {
		if codec != s {
			phones = append(phones, public)
		}
	}
	if len(phones) == 0 {
		return false
	}
	slices.Sort(phones)
	limit := policy.Exchange().RecordsPerFrame
	groups := (len(phones) + limit - 1) / limit
	if !slices.Equal(phones, state.members) || len(state.cursors) != groups {
		state.members = slices.Clone(phones)
		state.cursors = make([]string, groups)
		state.group = 0
	}
	group := state.group % groups
	selected := phones[group*limit : min((group+1)*limit, len(phones))]
	host := s.options.Identity.NostrPublicKey().Hex()
	if len(state.remove) > 0 {
		items := make([]policy.MailboxDelete, 0, len(state.remove))
		keys := make([]string, 0, len(state.remove))
		for _, id := range state.remove {
			owner := state.removeOwners[id]
			if owner == "" {
				owner = host
			}
			if codecs[owner] == nil {
				continue
			}
			items = append(items, policy.MailboxDelete{Recipient: owner, Event: id})
			if owner != host && !slices.Contains(keys, owner) {
				keys = append(keys, owner)
			}
		}
		if len(items) == 0 {
			state.remove, state.removeOwners = nil, nil
			return true
		}
		if len(keys) == 0 {
			keys = selected
		}
		claims, err := s.mailboxClaimsFor(ctx, codecs, keys)
		if err != nil {
			return true
		}
		if source.RemoveHosted(ctx, claims, items) == nil {
			state.remove, state.removeOwners = nil, nil
		}
		return true
	}
	claims, err := s.mailboxClaimsFor(ctx, codecs, selected)
	if err != nil {
		return true
	}
	after := state.cursors[group]
	page, err := source.FetchHosted(ctx, claims, after)
	members := map[string]bool{host: true}
	for _, public := range selected {
		members[public] = true
	}
	if err != nil || ctx.Err() != nil || !s.validMailboxPageMembers(source, after, page, now, members) {
		return true
	}
	family, _ := source.Kind.policy()
	for _, envelope := range page.Events {
		if ctx.Err() != nil || !s.currentDeliveryPolicy().Allows(family, true) {
			return true
		}
		owner := envelope.Acceptance.Recipient
		codec := codecs[owner]
		if codec == s {
			_, _, err = s.receiveEvent(ctx, nil, envelope.Payload, a, source.Kind)
		} else {
			var wrap nostr.Event
			if json.Unmarshal(envelope.Payload, &wrap) != nil {
				continue
			}
			var rumor nostr.Event
			rumor, err = codec.unwrap(ctx, wrap)
			if err == nil {
				_, err = s.consumePreparedPhone(ctx, a, codec, rumor.PubKey.Hex(), envelope.Payload, source.Kind, wrap, rumor)
			}
		}
		if err == nil {
			if state.removeOwners == nil {
				state.removeOwners = make(map[string]string, policy.MailboxPageEvents)
			}
			state.remove = append(state.remove, envelope.Acceptance.Event)
			state.removeOwners[envelope.Acceptance.Event] = owner
		}
	}
	state.cursors[group] = page.Next
	if !page.More {
		state.cursors[group] = ""
	}
	state.group = (group + 1) % groups
	return true
}
