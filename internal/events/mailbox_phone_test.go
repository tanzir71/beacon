package events

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestHostedMailboxRecoverySmoke(t *testing.T) {
	b := NewService(Options{Identity: newIdentity(t), DatabasePath: filepath.Join(t.TempDir(), "mailbox.db")})
	start(t, b)
	a := NewService(Options{Identity: newIdentity(t), DatabasePath: filepath.Join(t.TempDir(), "sender.db"), PhonePaths: func(context.Context, string, string) ([]DeliveryPath, error) {
		return []DeliveryPath{{Kind: PathBeaconMailbox, Deliver: func(ctx context.Context, _ string, payload []byte) (DeliveryResult, error) {
			fact, err := b.StoreMailbox(ctx, payload)
			return DeliveryResult{Retained: &fact}, err
		}}}, nil
	}})
	start(t, a)
	c := NewService(Options{Identity: newIdentity(t), DatabasePath: filepath.Join(t.TempDir(), "receiver.db")})
	start(t, c)
	phone := joinMessagePhone(t, a, "Mailbox sender phone")
	var receivers []PhoneSession
	for range policy.Exchange().RecordsPerFrame + 1 {
		receivers = append(receivers, joinMessagePhone(t, c, "Mailbox receiver phone"))
	}
	slices.SortFunc(receivers, func(a, b PhoneSession) int {
		if a.Guest.PublicKey < b.Guest.PublicKey {
			return -1
		}
		if a.Guest.PublicKey > b.Guest.PublicKey {
			return 1
		}
		return 0
	})
	target := receivers[len(receivers)-1]
	message, err := a.PhoneSend(t.Context(), phone.Credential, phone.CSRFToken, target.Guest.PublicKey, "recover a phone without borrowing the host's identity")
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool {
		messages, err := a.PhoneMessages(t.Context(), phone.Credential, target.Guest.PublicKey)
		return err == nil && len(messages) == 1 && messages[0].Status == "in_mailbox"
	})
	claims, err := c.MailboxHostedClaims(t.Context(), []string{target.Guest.PublicKey})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.HostedMailboxPage(t.Context(), a.options.Identity.NostrPublicKey().Hex(), claims, ""); err == nil {
		t.Fatal("phone claim authorized a different secured host")
	}
	page, err := b.HostedMailboxPage(t.Context(), c.options.Identity.NostrPublicKey().Hex(), claims, "")
	if err != nil || len(page.Events) != 1 {
		t.Fatal("authorized phone page", page, err)
	}
	items := []policy.MailboxDelete{{Recipient: target.Guest.PublicKey, Event: page.Events[0].Acceptance.Event}, {Recipient: phone.Guest.PublicKey, Event: page.Events[0].Acceptance.Event}}
	if err := b.DeleteHostedMailbox(t.Context(), c.options.Identity.NostrPublicKey().Hex(), claims, items); err == nil {
		t.Fatal("foreign recipient in cleanup batch")
	}
	if page, err := b.HostedMailboxPage(t.Context(), c.options.Identity.NostrPublicKey().Hex(), claims, ""); err != nil || len(page.Events) != 1 {
		t.Fatal("invalid cleanup partially deleted the page", page, err)
	}
	bad, refuseDelete := true, true
	removed, maxClaims := 0, 0
	source := func(node *Service) MailboxSource {
		return MailboxSource{Kind: PathBeaconMailbox, PublicKey: b.options.Identity.NostrPublicKey().Hex(), Fetch: func(ctx context.Context, after string) (policy.MailboxPage, error) {
			return b.MailboxPage(ctx, node.options.Identity.NostrPublicKey().Hex(), after)
		}, Remove: func(ctx context.Context, id string) error {
			return b.DeleteMailbox(ctx, node.options.Identity.NostrPublicKey().Hex(), id)
		},
			FetchHosted: func(ctx context.Context, claims []byte, after string) (policy.MailboxPage, error) {
				var set offlineHostedSet
				if json.Unmarshal(claims, &set) != nil {
					t.Fatal("claims")
				}
				maxClaims = max(maxClaims, len(set.Claims))
				if len(set.Claims) > policy.Exchange().RecordsPerFrame {
					t.Fatal("per-frame authorization bound")
				}
				page, err := b.HostedMailboxPage(ctx, node.options.Identity.NostrPublicKey().Hex(), claims, after)
				if node == c && bad && len(page.Events) > 0 {
					page.Events[0].Acceptance.Recipient = node.options.Identity.NostrPublicKey().Hex()
				}
				return page, err
			}, RemoveHosted: func(ctx context.Context, claims []byte, items []policy.MailboxDelete) error {
				if node == c && removed == 0 {
					messages, err := c.PhoneMessages(ctx, target.Credential, phone.Guest.PublicKey)
					if err != nil || len(messages) != 1 || messages[0].ID != message.ID {
						t.Fatal("delete before phone commit", messages, err)
					}
					if refuseDelete {
						return errors.New("temporary cleanup failure")
					}
				}
				if err := b.DeleteHostedMailbox(ctx, node.options.Identity.NostrPublicKey().Hex(), claims, items); err != nil {
					return err
				}
				removed += len(items)
				return nil
			}}
	}
	c.mu.Lock()
	cScope := c.active
	c.mu.Unlock()
	state := &mailboxRecoveryState{}
	c.recoverMailbox(t.Context(), cScope, source(c), state, time.Now()) // First eight identities.
	c.recoverMailbox(t.Context(), cScope, source(c), state, time.Now()) // Last identity, invalid page.
	if maxClaims != policy.Exchange().RecordsPerFrame || len(state.remove) != 0 {
		t.Fatal("bad page advanced cleanup", maxClaims, state)
	}
	if messages, err := c.PhoneMessages(t.Context(), target.Credential, phone.Guest.PublicKey); err != nil || len(messages) != 0 {
		t.Fatal("unqualified page committed", messages, err)
	}
	bad = false
	c.recoverMailbox(t.Context(), cScope, source(c), state, time.Now())
	if len(state.remove) != 1 {
		t.Fatal("committed phone lost cleanup ownership", state)
	}
	c.recoverMailbox(t.Context(), cScope, source(c), state, time.Now())
	if len(state.remove) != 1 || removed != 0 {
		t.Fatal("failed delete lost retry", state)
	}
	refuseDelete = false
	c.recoverMailbox(t.Context(), cScope, source(c), state, time.Now())
	if removed != 1 {
		t.Fatal("recipient-bound cleanup")
	}
	packets, err := c.OfflineEvents(t.Context())
	if err != nil || len(packets) != 1 {
		t.Fatal("durable phone receipt", len(packets), err)
	}
	if _, err := b.StoreMailbox(t.Context(), packets[0]); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	aScope := a.active
	a.mu.Unlock()
	a.recoverMailbox(t.Context(), aScope, source(a), &mailboxRecoveryState{}, time.Now())
	messages, err := a.PhoneMessages(t.Context(), phone.Credential, target.Guest.PublicKey)
	if err != nil || len(messages) != 1 || messages[0].Status != "delivered" || messages[0].FirstPath != PathBeaconMailbox || messages[0].Receipts[0].Kind != PathBeaconMailbox {
		t.Fatal("phone recipient proof", messages, err)
	}
	// The terminal's exact verified mailbox commitment retires sender return
	// work; receipt forwarding acceptance alone did not do so.
	eventually(t, func() bool { packets, err := a.OfflineEvents(t.Context()); return err == nil && len(packets) == 0 })
	c.recoverMailbox(t.Context(), cScope, source(c), state, time.Now())
	c.recoverMailbox(t.Context(), cScope, source(c), state, time.Now())
	if packets, err := c.OfflineEvents(t.Context()); err != nil || len(packets) != 0 {
		t.Fatal("terminal did not consume phone receipt", len(packets), err)
	}
	if messages, err := c.Messages(t.Context(), phone.Guest.PublicKey); err != nil || len(messages) != 0 {
		t.Fatal("phone inbox leaked into desktop", messages, err)
	}
}
