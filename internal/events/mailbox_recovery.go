package events

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
)

// MailboxSource is an introduced secured mailbox, never a recipient-selected
// URL. Callbacks must honor context and revalidate source/policy at actual I/O.
type MailboxSource struct {
	Kind      PathKind
	PublicKey string
	Fetch     func(context.Context, string) (policy.MailboxPage, error)
	Remove    func(context.Context, string) error
	// Hosted callbacks share this source's request clock; their signed actor
	// groups fit the existing per-frame record bound, never per-phone workers.
	FetchHosted  func(context.Context, []byte, string) (policy.MailboxPage, error)
	RemoveHosted func(context.Context, []byte, []policy.MailboxDelete) error
}

// Three recovery operations/minute leave room under the unchanged four-request
// exchange ceiling for stores/introductions. Remote shared quotas still apply.
const mailboxRecoveryInterval = 20 * time.Second

type mailboxRecoveryState struct {
	cursor       string
	next         time.Time
	remove       []string // At most one page of IDs; only durably consumed packets.
	removeOwners map[string]string
	members      []string
	cursors      []string
	group        int
}

func mailboxSourceKey(source MailboxSource) string {
	return string(source.Kind) + "/" + source.PublicKey
}

func (s *Service) mailboxSources(ctx context.Context) ([]MailboxSource, error) {
	sources, err := s.options.Mailboxes(ctx)
	if err != nil {
		return nil, err
	}
	if len(sources) > MaxDeliveryPaths {
		return nil, ErrDeliveryPaths
	}
	seen := make(map[string]bool, len(sources))
	selected := make([]MailboxSource, 0, len(sources))
	permission := s.currentDeliveryPolicy()
	for _, source := range sources {
		family, mailbox := source.Kind.policy()
		key := mailboxSourceKey(source)
		if !mailbox || !canonicalEventID(source.PublicKey) || source.Fetch == nil || source.Remove == nil || (source.FetchHosted == nil) != (source.RemoveHosted == nil) || seen[key] {
			return nil, ErrDeliveryPaths
		}
		seen[key] = true
		if permission.Valid() && permission.Allows(family, true) {
			selected = append(selected, source)
		}
	}
	slices.SortFunc(selected, func(a, b MailboxSource) int {
		if mailboxSourceKey(a) < mailboxSourceKey(b) {
			return -1
		}
		if mailboxSourceKey(a) > mailboxSourceKey(b) {
			return 1
		}
		return 0
	})
	return selected, nil
}

// Validate the entire bounded page before consuming anything or accepting a
// cursor. Remote commitment, outer envelope and secured source must all agree.
func (s *Service) validMailboxPage(source MailboxSource, after string, page policy.MailboxPage, now time.Time) bool {
	return s.validMailboxPageMembers(source, after, page, now, map[string]bool{s.options.Identity.NostrPublicKey().Hex(): true})
}

func (s *Service) validMailboxPageMembers(source MailboxSource, after string, page policy.MailboxPage, now time.Time, members map[string]bool) bool {
	if len(page.Events) > policy.MailboxPageEvents || page.Next != "" && !canonicalEventID(page.Next) || page.Next < after || page.More && page.Next <= after {
		return false
	}
	previous, bytes := after, 0
	for _, envelope := range page.Events {
		bytes += len(envelope.Payload) + len(envelope.Acceptance.Proof)
		if bytes > policy.MailboxPageBytes {
			return false
		}
		event, recipient, _, err := s.mailboxPacket(envelope.Payload, now, s.verifySignature)
		if err != nil || !members[recipient] || event.ID.Hex() <= previous || !validMailboxAcceptance(envelope.Acceptance, source.PublicKey, recipient, event.ID.Hex(), now, true, s.verifySignature) {
			return false
		}
		previous = event.ID.Hex()
	}
	if page.Next < previous {
		return false
	}
	encoded, err := json.Marshal(page)
	return err == nil && len(encoded) <= policy.MailboxPageBytes
}

func (s *Service) recoverMailbox(ctx context.Context, a *invocation, source MailboxSource, state *mailboxRecoveryState, now time.Time) {
	state.next = now.Add(mailboxRecoveryInterval)
	family, _ := source.Kind.policy()
	if !s.currentDeliveryPolicy().Allows(family, true) {
		return
	}
	op, stop := context.WithTimeout(ctx, 2*time.Second)
	defer stop()
	if source.FetchHosted != nil && a.phones.available.Load() && s.recoverHostedMailbox(op, a, source, state, now) {
		return
	}
	// A source without the new protocol still serves the computer. Phone cleanup
	// can be rediscovered after a later supported fetch; never delete as the host.
	if len(state.removeOwners) > 0 {
		state.remove = slices.DeleteFunc(state.remove, func(id string) bool {
			return state.removeOwners[id] != "" && state.removeOwners[id] != s.options.Identity.NostrPublicKey().Hex()
		})
		state.removeOwners = nil
	}
	if len(state.remove) > 0 {
		if source.Remove(op, state.remove[0]) == nil {
			state.remove = state.remove[1:]
		}
		return
	}
	page, err := source.Fetch(op, state.cursor)
	if err != nil || op.Err() != nil || !s.validMailboxPage(source, state.cursor, page, now) {
		return
	}
	for _, envelope := range page.Events {
		if op.Err() != nil || !s.currentDeliveryPolicy().Allows(family, true) {
			return
		}
		// This invocation-bound receive atomically commits message/control and
		// its canonical receipt outbox. No network operation holds its SQL txn.
		if _, _, err := s.receiveEvent(op, nil, envelope.Payload, a, source.Kind); err == nil {
			state.remove = append(state.remove, envelope.Acceptance.Event)
		}
	}
	state.cursor = page.Next
	if !page.More {
		state.cursor = ""
	} // Revisit lower IDs and deferred packets.
}

func (s *Service) recoverMailboxes(ctx context.Context, a *invocation) error {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	states := make(map[string]*mailboxRecoveryState)
	turn := 0
	for {
		op, stop := context.WithTimeout(ctx, 2*time.Second)
		sources, err := s.mailboxSources(op)
		stop()
		if ctx.Err() != nil {
			return nil
		}
		if err == ErrDeliveryPaths {
			return err
		}
		if err == nil {
			for key, state := range states {
				if !time.Now().Before(state.next) && !slices.ContainsFunc(sources, func(source MailboxSource) bool { return mailboxSourceKey(source) == key }) {
					delete(states, key)
				}
			}
			for offset := 0; offset < len(sources); offset++ {
				index := (turn + offset) % len(sources)
				source := sources[index]
				key := mailboxSourceKey(source)
				state := states[key]
				if state == nil {
					if len(states) >= MaxDeliveryPaths {
						continue
					}
					state = &mailboxRecoveryState{}
					states[key] = state
				}
				now := time.Now()
				if now.Before(state.next) {
					continue
				}
				s.recoverMailbox(ctx, a, source, state, now)
				turn = (index + 1) % len(sources)
				break
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		case <-a.mailboxWake:
		}
	}
}
