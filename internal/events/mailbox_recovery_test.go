package events

import (
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestMailboxRecoveryCommitBeforeDeleteSmoke(t *testing.T) {
	aID, bID, cID := newIdentity(t), newIdentity(t), newIdentity(t)
	a := NewService(Options{Identity: aID, DatabasePath: filepath.Join(t.TempDir(), "a.db")})
	b := NewService(Options{Identity: bID, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	c := NewService(Options{Identity: cID, DatabasePath: filepath.Join(t.TempDir(), "c.db")})
	start(t, a)
	start(t, b)
	start(t, c)
	if _, err := a.Send(t.Context(), cID.NostrPublicKey().Hex(), "recover before deleting the retained copy"); err != nil {
		t.Fatal(err)
	}
	packets, err := a.WrappedEvents(t.Context())
	if err != nil || len(packets) != 1 {
		t.Fatal(err)
	}
	if _, err := b.StoreMailbox(t.Context(), packets[0]); err != nil {
		t.Fatal(err)
	}
	var removed int
	bad, refuseDelete := true, true
	source := MailboxSource{Kind: PathBeaconMailbox, PublicKey: bID.NostrPublicKey().Hex(), Fetch: func(ctx context.Context, after string) (policy.MailboxPage, error) {
		page, err := b.MailboxPage(ctx, cID.NostrPublicKey().Hex(), after)
		if bad && len(page.Events) > 0 {
			page.Events[0].Acceptance.Mailbox = aID.NostrPublicKey().Hex()
		}
		return page, err
	}, Remove: func(ctx context.Context, id string) error {
		messages, err := c.Messages(ctx, aID.NostrPublicKey().Hex())
		if err != nil || len(messages) != 1 {
			t.Fatal("delete before message commit", messages, err)
		}
		pending, err := c.PendingReceipts(ctx)
		if err != nil || len(pending) != 1 {
			t.Fatal("delete before durable receipt", pending, err)
		}
		if refuseDelete {
			return errors.New("mailbox temporarily unavailable")
		}
		removed++
		return b.DeleteMailbox(ctx, cID.NostrPublicKey().Hex(), id)
	}}
	c.mu.Lock()
	scope := c.active
	c.mu.Unlock()
	state := &mailboxRecoveryState{}
	c.recoverMailbox(t.Context(), scope, source, state, time.Now())
	if removed != 0 || len(state.remove) != 0 || state.cursor != "" {
		t.Fatal("unqualified page advanced recovery", state)
	}
	bad = false
	// A valid page still cannot authorize deletion when local admission is full.
	var releaseAll []func()
	for range 32 {
		_, _, release, err := c.acquire(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		releaseAll = append(releaseAll, release)
	}
	c.recoverMailbox(t.Context(), scope, source, state, time.Now())
	for _, release := range releaseAll {
		release()
	}
	if removed != 0 || len(state.remove) != 0 {
		t.Fatal("busy recipient authorized deletion", state)
	}
	c.recoverMailbox(t.Context(), scope, source, state, time.Now())
	if removed != 0 || len(state.remove) != 1 {
		t.Fatal("fetch deleted or lost committed ID", state)
	}
	c.recoverMailbox(t.Context(), scope, source, state, time.Now())
	if removed != 0 || len(state.remove) != 1 {
		t.Fatal("failed delete lost retry ownership", state)
	}
	refuseDelete = false
	c.recoverMailbox(t.Context(), scope, source, state, time.Now())
	page, err := b.MailboxPage(t.Context(), cID.NostrPublicKey().Hex(), "")
	if err != nil || len(page.Events) != 0 || removed != 1 {
		t.Fatal("committed packet not retired", page, removed, err)
	}
}

func TestAutomaticMailboxRecoveryRetainsReceiptSmoke(t *testing.T) {
	aID, bID, cID := newIdentity(t), newIdentity(t), newIdentity(t)
	a := NewService(Options{Identity: aID, DatabasePath: filepath.Join(t.TempDir(), "a.db")})
	b := NewService(Options{Identity: bID, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	start(t, a)
	start(t, b)
	sent, err := a.Send(t.Context(), cID.NostrPublicKey().Hex(), "automatic recovery queues a canonical return")
	if err != nil {
		t.Fatal(err)
	}
	packets, err := a.WrappedEvents(t.Context())
	if err != nil || len(packets) != 1 {
		t.Fatal(err)
	}
	if _, err := b.StoreMailbox(t.Context(), packets[0]); err != nil {
		t.Fatal(err)
	}
	var stores atomic.Int32
	options := Options{Identity: cID, DatabasePath: filepath.Join(t.TempDir(), "c.db"), Mailboxes: func(context.Context) ([]MailboxSource, error) {
		return []MailboxSource{{Kind: PathBeaconMailbox, PublicKey: bID.NostrPublicKey().Hex(), Fetch: func(ctx context.Context, after string) (policy.MailboxPage, error) {
			return b.MailboxPage(ctx, cID.NostrPublicKey().Hex(), after)
		}, Remove: func(ctx context.Context, id string) error {
			return b.DeleteMailbox(ctx, cID.NostrPublicKey().Hex(), id)
		}}}, nil
	}, Paths: func(context.Context, string) ([]DeliveryPath, error) {
		return []DeliveryPath{{Kind: PathBeaconMailbox, Deliver: func(ctx context.Context, _ string, packet []byte) (DeliveryResult, error) {
			stores.Add(1)
			value, err := b.StoreMailbox(ctx, packet)
			return DeliveryResult{Retained: &value}, err
		}}}, nil
	}}
	c := NewService(options)
	stop := start(t, c)
	eventually(t, func() bool {
		scope, ctx, release, err := c.acquire(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		tx, err := scope.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		value, err := c.readReceiptOutbox(ctx, tx, sent.ID)
		return err == nil && len(value.Returns) == 1 && len(value.Returns[0].Mailboxes) == 1
	})
	stop()
	// Recovering the same original would explicitly request another return;
	// suppress only background recovery here while checking restart evidence.
	options.Mailboxes = nil
	c = NewService(options)
	start(t, c)
	scope, ctx, release, err := c.acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	tx, err := scope.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	value, err := c.readReceiptOutbox(ctx, tx, sent.ID)
	if err != nil || len(value.Returns) != 1 || !value.Returns[0].Pending || len(value.Returns[0].Mailboxes) != 1 {
		_ = tx.Rollback()
		t.Fatal("restart lost pending retained receipt", value, err)
	}
	value.Returns[0].Next = time.Now().UnixMilli()
	if err := c.writeReceiptOutbox(ctx, tx, value); err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := c.retryControl(ctx, scope, false); err != nil {
		t.Fatal(err)
	}
	if stores.Load() != 1 {
		t.Fatal("live receipt commitment was stored again", stores.Load())
	}
	page, err := b.MailboxPage(ctx, aID.NostrPublicKey().Hex(), "")
	if err != nil || len(page.Events) != 1 {
		t.Fatal(page, err)
	}
	terminal, err := a.ReceiveVia(ctx, PathBeaconMailbox, page.Events[0].Payload)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.ReceiveVia(ctx, PathBeaconMailbox, terminal); err != nil {
		t.Fatal(err)
	}
	pending, err := c.PendingReceipts(ctx)
	if err != nil || len(pending) != 0 {
		t.Fatal("mailbox-forwarded terminal proof did not retire receipt", pending, err)
	}
}
