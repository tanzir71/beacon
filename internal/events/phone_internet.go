package events

import (
	"context"
	"encoding/json"
	"slices"

	"fiatjaf.com/nostr"
)

// Select only a key already held by this exact Events invocation. WSS forwards
// ordinary SDK gift wraps; its account/transport identity cannot select authors.
func (s *Service) receiveInternetOwned(ctx context.Context, endpoint string, packet []byte, scope *invocation) error {
	if len(packet) == 0 || len(packet) > MaxPayloadBytes {
		return ErrStore
	}
	var wrap nostr.Event
	if json.Unmarshal(packet, &wrap) != nil {
		return ErrStore
	}
	owner, ok := internetRecipient(wrap.Tags)
	if !ok {
		return ErrStore
	}
	if owner == s.options.Identity.NostrPublicKey().Hex() {
		_, _, err := s.receiveEventFromSource(ctx, nil, packet, scope, PathInternet, endpoint)
		return err
	}
	a, ctx, release, err := s.acquireFor(ctx, scope)
	if err != nil {
		return err
	}
	defer release()
	key, err := s.heldPhone(ctx, a.db, owner)
	if err != nil {
		return err
	}
	codec := s.phoneCodec(a, key)
	rumor, err := codec.unwrap(ctx, wrap)
	if err != nil {
		return err
	}
	checkpoint := s.internetCheckpointState(ctx, endpoint, wrap, rumor, false, owner)
	_, err = s.consumePreparedPhone(ctx, a, codec, rumor.PubKey.Hex(), packet, PathInternet, wrap, rumor, checkpoint)
	if err == nil {
		a.admissionReleased()
	}
	return s.deferInternet(ctx, a, endpoint, wrap, rumor, err, owner)
}

// Capture the membership generation before reading authenticated held keys so a
// concurrent join cannot be lost. This set shares the existing WSS connection.
func (s *Service) internetRecipients(ctx context.Context, scope *invocation) ([]string, <-chan struct{}, error) {
	a, ctx, release, err := s.acquireFor(ctx, scope)
	if err != nil {
		return nil, nil, err
	}
	defer release()
	a.phones.mu.Lock()
	changes := a.phones.changed
	a.phones.mu.Unlock()
	codecs, err := s.offlinePhoneCodecs(ctx, a, a.db)
	if err != nil {
		return nil, nil, err
	}
	keys := make([]string, 0, len(codecs))
	for key := range codecs {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys, changes, nil
}

func (a *internetSession) recipientFilter() nostr.Filter {
	a.mu.Lock()
	keys := slices.Clone(a.recipients)
	a.mu.Unlock()
	return nostr.Filter{Kinds: []nostr.Kind{1059}, Tags: nostr.TagMap{"p": keys}}
}

func (a *internetSession) acceptsRecipient(tags nostr.Tags) bool {
	key, ok := internetRecipient(tags)
	if !ok {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Contains(a.recipients, key)
}

func internetRecipient(tags nostr.Tags) (string, bool) {
	key := ""
	for _, tag := range tags {
		if len(tag) > 0 && tag[0] == "p" {
			if key != "" || len(tag) < 2 || !canonicalPublic(tag[1]) {
				return "", false
			}
			key = tag[1]
		}
	}
	return key, key != ""
}

func (c *InternetClient) subscription(a *internetSession) *nostr.ReqEnvelope {
	filter := a.recipientFilter()
	filter.Limit = QueryLimit
	if c.options.History != nil {
		filter.Limit, filter.LimitZero = 0, true
	}
	return &nostr.ReqEnvelope{SubscriptionID: internetSubscription, Filters: []nostr.Filter{filter}}
}

// The existing history worker updates membership on the existing connection.
// Byte funding can wait under its owned lifetime without holding a SQL lease.
func (c *InternetClient) refreshPhoneRecipients(a *internetSession) error {
	op, cancel := internetOperation(a.ctx)
	keys, changes, err := c.options.History.internetRecipients(op, a.historyStore)
	cancel()
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.phoneChanges = changes
	changed := !slices.Equal(keys, a.recipients)
	if changed {
		a.recipients = keys
		a.deferredEpoch++ // An older filter cannot establish new-set reconciliation.
		a.reconciled.Store(false)
		a.historyAvailable.Store(false)
	}
	a.mu.Unlock()
	if !changed {
		return nil
	}
	return a.historyWrite(a.ctx, c.subscription(a))
}
