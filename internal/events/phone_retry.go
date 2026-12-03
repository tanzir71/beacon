package events

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
	"strings"
	"time"
)

// All phone writes share this transaction boundary. Never hold its lock or the
// single SQL connection over a delivery callback: that callback may commit a
// recipient receipt in this same store.
func (s *Service) updatePhoneEntry(ctx context.Context, a *invocation, owner, id string, change func(*Service, *phoneEntry) error) error {
	a.phoneEvidence.Lock()
	defer a.phoneEvidence.Unlock()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	key, err := s.heldPhone(ctx, tx, owner)
	if err != nil {
		return err
	}
	codec := s.phoneCodec(a, key)
	entry, err := codec.phoneEntry(ctx, tx, owner, id)
	if err != nil {
		return err
	}
	if err := change(codec, &entry); err != nil {
		return err
	}
	if err := codec.savePhoneEntry(ctx, tx, &entry, false); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if entry.releasedCapacity() {
		a.admissionReleased()
	}
	return nil
}

// One bounded worker, owned and joined by the existing Events Run. Terminal
// proofs free receipt capacity before receipts and originals use that capacity.
func (s *Service) retryPhone(ctx context.Context, a *invocation) error {
	if !a.phones.available.Load() {
		return nil
	}
	for _, completion := range []bool{true, false} {
		if err := s.retryPhoneControl(ctx, a, completion); err != nil {
			return err
		}
	}
	var owner, id string
	err := a.db.QueryRowContext(ctx, `SELECT owner,id FROM phone_messages WHERE outgoing=1 AND status='queued' AND next<=? ORDER BY next,created,id,owner LIMIT 1`, time.Now().UnixMilli()).Scan(&owner, &id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	key, err := s.heldPhone(ctx, a.db, owner)
	if err != nil {
		return err
	}
	codec := s.phoneCodec(a, key)
	entry, err := codec.phoneEntry(ctx, a.db, owner, id)
	if err != nil {
		return err
	}
	attemptCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	attemptCtx = context.WithValue(attemptCtx, internetOriginalOfferKey{}, true)
	attemptCtx = context.WithValue(attemptCtx, originalOfferIDKey{}, id)
	paths, err := codec.deliveryPaths(attemptCtx, entry.peer)
	if err != nil {
		return err
	}
	paths = slices.DeleteFunc(paths, func(path DeliveryPath) bool { return hasLiveMailbox(entry.message, path.Kind, time.Now()) })
	now := time.Now()
	claimed := false
	err = s.updatePhoneEntry(ctx, a, owner, id, func(_ *Service, current *phoneEntry) error {
		if current.message.Status != "queued" || current.next > now.UnixMilli() {
			return nil
		}
		current.next = now.Add(4 * time.Second).UnixMilli()
		for _, path := range paths {
			index := slices.IndexFunc(current.message.Paths, func(value PathOutcome) bool { return value.Kind == path.Kind })
			if index < 0 {
				current.message.Paths = append(current.message.Paths, PathOutcome{Kind: path.Kind})
				index = len(current.message.Paths) - 1
			}
			value := &current.message.Paths[index]
			if value.Offers == math.MaxUint64 {
				return ErrStore
			}
			value.Offers++
			value.StartedAt = max(now.UnixMilli(), value.StartedAt)
			value.FinishedAt, value.Status = 0, "attempting"
			value.Recent = append(value.Recent, PathAttempt{Offer: value.Offers, StartedAt: value.StartedAt, Status: "attempting"})
			if len(value.Recent) > MaxPathHistory {
				value.Recent = slices.Clone(value.Recent[len(value.Recent)-MaxPathHistory:])
			}
		}
		slices.SortFunc(current.message.Paths, func(a, b PathOutcome) int { return strings.Compare(string(a.Kind), string(b.Kind)) })
		claimed = true
		return nil
	})
	if err != nil || !claimed || len(paths) == 0 {
		return err
	}
	results, join := startPathOffers(attemptCtx, paths, entry.peer, entry.payload)
	defer join()
	allHard := !hasLiveMailbox(entry.message, "", now)
	var saveErr error
	for range paths {
		result := <-results
		if ctx.Err() != nil || saveErr != nil {
			continue
		}
		saveErr = s.updatePhoneEntry(ctx, a, owner, id, func(codec *Service, current *phoneEntry) error {
			index := slices.IndexFunc(current.message.Paths, func(value PathOutcome) bool { return value.Kind == result.kind })
			if index < 0 {
				return ErrStore
			}
			if result.err == nil && result.result.Retained != nil {
				fact, err := codec.mailboxOfferFact(result.kind, current.peer, current.payload, *result.result.Retained, result.at)
				if err != nil {
					result.err = err
					result.result = DeliveryResult{}
				} else {
					current.message.Mailboxes = mergeMailboxFacts(current.message.Mailboxes, []MailboxFact{fact})
					result.result.Accepted = true
				}
			}
			status := "failed"
			switch {
			case result.err == nil && result.result.Acknowledged:
				status = "accepted"
				// Transport ACK alone cannot impersonate a hosted identity's
				// recipient-signed confirmation.
				if slices.ContainsFunc(current.message.Receipts, func(receipt DeviceReceipt) bool { return receipt.Kind == result.kind }) {
					status = "delivered"
				}
				allHard = false
			case result.result.Accepted:
				status = "accepted"
				allHard = false
			case errors.Is(result.err, ErrNoPath) || result.err == nil:
				status = "unavailable"
				allHard = false
			}
			current.message.Paths[index].complete(status, result.at.UnixMilli())
			return nil
		})
		if saveErr != nil {
			cancel()
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if saveErr != nil {
		return saveErr
	}
	return s.updatePhoneEntry(ctx, a, owner, id, func(_ *Service, current *phoneEntry) error {
		delay := 4 * time.Second
		if allHard && current.message.Status == "queued" {
			current.attempts = min(current.attempts+1, 16)
			if current.attempts == 16 {
				current.message.Status = "failed"
			}
			delay = 250 * time.Millisecond << min(current.attempts-1, 4)
		}
		current.next = time.Now().Add(delay).UnixMilli()
		return nil
	})
}

func (s *Service) retryPhoneControl(ctx context.Context, a *invocation, completion bool) error {
	column := "receipt"
	if completion {
		column = "completion"
	}
	var owner, id string
	err := a.db.QueryRowContext(ctx, "SELECT owner,id FROM phone_messages WHERE "+column+"_pending>0 AND "+column+"_next<=? ORDER BY "+column+"_next,id,owner LIMIT 1", time.Now().UnixMilli()).Scan(&owner, &id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var offer receiptReturn
	var recipient string
	var codec *Service
	err = s.updatePhoneEntry(ctx, a, owner, id, func(currentCodec *Service, entry *phoneEntry) error {
		codec = currentCodec
		value := &entry.receipts
		if completion {
			value = &entry.completions
		}
		for index := range value.Returns {
			item := &value.Returns[index]
			if item.Pending && item.Next <= time.Now().UnixMilli() {
				offer = *item
				offer.Packet = bytes.Clone(item.Packet)
				item.Next = time.Now().Add(4 * time.Second).UnixMilli()
				recipient = value.Recipient
				break
			}
		}
		return nil
	})
	if err != nil || recipient == "" {
		return err
	}
	attemptCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	attemptCtx = context.WithValue(attemptCtx, hostedControlKey{}, hostedControlRef{id: id, kind: offer.Kind, generation: offer.Generation, completion: completion})
	sources, err := s.phoneInternetReturnSources(attemptCtx, a, codec, id, recipient, offer, completion)
	if err != nil {
		if ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
			return nil // The bounded attempt remains queued; the owner is healthy.
		}
		return err
	}
	if len(sources) > 0 {
		attemptCtx = context.WithValue(attemptCtx, internetReturnSourcesKey{}, sources)
	}
	paths, err := codec.deliveryPaths(attemptCtx, recipient)
	if err != nil {
		return err
	}
	paths = slices.DeleteFunc(paths, func(path DeliveryPath) bool {
		return hasLiveMailbox(Message{Mailboxes: offer.Mailboxes}, path.Kind, time.Now())
	})
	results, join := startPathOffers(attemptCtx, paths, recipient, offer.Packet)
	defer join()
	var saveErr error
	for range paths {
		result := <-results
		if ctx.Err() != nil || saveErr != nil || result.err != nil {
			continue
		}
		saveErr = s.updatePhoneEntry(ctx, a, owner, id, func(codec *Service, entry *phoneEntry) error {
			value := &entry.receipts
			if completion {
				value = &entry.completions
			}
			item := phoneReturn(value, offer.Kind)
			if item == nil || item.Generation != offer.Generation || !item.Pending || !bytes.Equal(item.Packet, offer.Packet) {
				return nil
			}
			if completion && (result.result.Acknowledged || result.result.internetAccepted) {
				item.Pending, item.Next = false, 0
			} else if completion && result.result.Retained != nil {
				// A terminal creates no ACK loop. Only the exact mailbox's SDK
				// retention proof, rather than bare forwarding acceptance, retires it.
				if _, err := codec.mailboxOfferFact(result.kind, recipient, offer.Packet, *result.result.Retained, result.at); err == nil {
					item.Pending, item.Next = false, 0
				}
			} else if !completion && result.result.Retained != nil {
				fact, err := codec.mailboxOfferFact(result.kind, recipient, offer.Packet, *result.result.Retained, result.at)
				if err != nil {
					return nil
				}
				item.Mailboxes = mergeMailboxFacts(item.Mailboxes, []MailboxFact{fact})
				limitControlMailboxFacts(value)
			}
			return nil
		})
		if saveErr != nil {
			cancel()
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return saveErr
}
