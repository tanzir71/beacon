package events

import (
	"cmp"
	"encoding/json"
	"slices"
	"time"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/links/policy"
)

const MaxMailboxFacts = MaxDeliveryPaths

// MailboxFact is private, encrypted sender evidence of a named durable commit.
// It proves neither the device's receipt nor the mailbox's current reachability.
type MailboxFact struct {
	Kind       PathKind                 `json:"kind"`
	Acceptance policy.MailboxAcceptance `json:"acceptance"`
}

func mailboxFactOrder(a, b MailboxFact) int {
	if order := cmp.Compare(a.Kind, b.Kind); order != 0 {
		return order
	}
	return cmp.Compare(a.Acceptance.Mailbox, b.Acceptance.Mailbox)
}

func mergeMailboxFacts(old, next []MailboxFact) []MailboxFact {
	var result []MailboxFact
	for _, values := range [][]MailboxFact{old, next} {
		for _, value := range values {
			index := slices.IndexFunc(result, func(current MailboxFact) bool { return mailboxFactOrder(current, value) == 0 })
			if index < 0 {
				result = append(result, value)
			} else if value.Acceptance.ExpiresAt > result[index].Acceptance.ExpiresAt {
				result[index] = value
			}
		}
	}
	if len(result) > MaxMailboxFacts {
		slices.SortFunc(result, func(a, b MailboxFact) int {
			if order := cmp.Compare(b.Acceptance.ExpiresAt, a.Acceptance.ExpiresAt); order != 0 {
				return order
			}
			return mailboxFactOrder(a, b)
		})
		result = result[:MaxMailboxFacts]
	}
	slices.SortFunc(result, mailboxFactOrder)
	return result
}

func (s *Service) validMailboxFacts(m Message) bool {
	if len(m.Mailboxes) > MaxMailboxFacts || m.Mailbox != "" || m.MailboxExpiresAt != 0 {
		return false
	}
	for i, fact := range m.Mailboxes {
		_, mailbox := fact.Kind.policy()
		if !mailbox || m.From != s.options.Identity.NostrPublicKey().Hex() || i > 0 && mailboxFactOrder(m.Mailboxes[i-1], fact) >= 0 {
			return false
		}
		if !slices.ContainsFunc(m.Paths, func(path PathOutcome) bool {
			return path.Kind == fact.Kind && (path.Outcomes.Accepted > 0 || path.Outcomes.Delivered > 0)
		}) {
			return false
		}
		// Historical facts survive clock adjustment/expiry; only presentation
		// applies current-time freshness. Every signature and field is checked.
		at := time.Unix(fact.Acceptance.StoredAt, 0)
		if !validMailboxAcceptance(fact.Acceptance, fact.Acceptance.Mailbox, m.To, fact.Acceptance.Event, at, false, s.verifySignature) {
			return false
		}
	}
	return true
}

func hasLiveMailbox(m Message, kind PathKind, now time.Time) bool {
	for _, fact := range m.Mailboxes {
		if (kind == "" || fact.Kind == kind) && fact.Acceptance.StoredAt <= now.Unix()+300 && fact.Acceptance.ExpiresAt > now.Unix() {
			return true
		}
	}
	return false
}

func (s *Service) mailboxPresentation(m Message, now time.Time) Message {
	if m.Status != "queued" {
		if m.Status == "delivered" && m.FirstPath == PathBundle {
			m.Path = string(PathBundle)
		}
		return m
	}
	for _, fact := range m.Mailboxes {
		if fact.Acceptance.StoredAt > now.Unix()+300 || fact.Acceptance.ExpiresAt <= now.Unix() || fact.Acceptance.ExpiresAt <= m.MailboxExpiresAt {
			continue
		}
		m.Status = "in_mailbox"
		m.Path, _ = fact.Kind.policy()
		m.Mailbox = fact.Acceptance.Mailbox
		m.MailboxExpiresAt = fact.Acceptance.ExpiresAt
	}
	return m
}

func (s *Service) mailboxOfferFact(kind PathKind, recipient string, packet []byte, value policy.MailboxAcceptance, now time.Time) (MailboxFact, error) {
	_, mailbox := kind.policy()
	var event nostr.Event
	if !mailbox || len(packet) == 0 || len(packet) > MaxPayloadBytes || json.Unmarshal(packet, &event) != nil || !s.validOuter(event, false) || !validMailboxAcceptance(value, value.Mailbox, recipient, event.ID.Hex(), now, true, s.verifySignature) {
		return MailboxFact{}, ErrDeliveryPaths
	}
	return MailboxFact{Kind: kind, Acceptance: value}, nil
}
