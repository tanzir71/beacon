package main

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"fiatjaf.com/nostr/nip17"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/identity"
	peerlinks "github.com/tanzir71/beacon/internal/links"
	"github.com/tanzir71/beacon/internal/platform/config"
)

func TestRemotePhoneDeliverySmoke(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	start := func() *peerRuntime {
		configuration := config.Default()
		runtime, cleanup, err := newPeerRuntime(t.TempDir(), true, func() config.Config { return configuration })
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(cleanup)
		runCtx, stop := context.WithCancel(ctx)
		done := make(chan error, 1)
		go func() { done <- runNetworkWorkers(runCtx, runtime.events.Run, runtime.runLinks) }()
		t.Cleanup(func() {
			stop()
			select {
			case err := <-done:
				if err != nil {
					t.Error(err)
				}
			case <-time.After(5 * time.Second):
				t.Error("peer runtime did not join")
			}
		})
		waitMessaging(ctx, t, func() bool { return runtime.events.Ready() && runtime.links.Ready() })
		return runtime
	}
	a, b := start(), start()
	if err := a.links.ConnectLAN(ctx, b.identity.PeerID().String(), b.links.Addresses()); err != nil {
		t.Fatal(err)
	}
	join := func(runtime *peerRuntime, name string) events.PhoneSession {
		invitation, err := runtime.events.IssuePhoneInvite(ctx)
		if err != nil {
			t.Fatal(err)
		}
		phone, err := runtime.events.JoinPhone(ctx, invitation.Token, name)
		if err != nil {
			t.Fatal(err)
		}
		return phone
	}
	first, second := join(a, "Phone A"), join(b, "Phone B")
	aKey, bKey := a.identity.NostrPublicKey().Hex(), b.identity.NostrPublicKey().Hex()
	send := func(runtime *peerRuntime, phone events.PhoneSession, to, body string) events.Message {
		message, err := runtime.events.PhoneSend(ctx, phone.Credential, phone.CSRFToken, to, body)
		if err != nil {
			t.Fatal(err)
		}
		waitMessaging(ctx, t, func() bool {
			messages, err := runtime.events.PhoneMessages(ctx, phone.Credential, to)
			return err == nil && slices.ContainsFunc(messages, func(m events.Message) bool {
				return m.ID == message.ID && m.Status == "delivered" && m.FirstPath == events.PathBeacon && len(m.Receipts) > 0
			})
		})
		return message
	}
	message := send(a, first, bKey, "Phone A reaches the other computer")
	root, err := b.events.Messages(ctx, first.Guest.PublicKey)
	if err != nil || len(root) != 1 || root[0].ID != message.ID || root[0].From != first.Guest.PublicKey {
		t.Fatal("remote host saw wrong author", root, err)
	}
	if _, err := b.send(ctx, first.Guest.PublicKey, "Remote desktop reply"); err != nil {
		t.Fatal(err)
	}
	waitMessaging(ctx, t, func() bool {
		messages, err := a.events.PhoneMessages(ctx, first.Credential, bKey)
		return err == nil && slices.ContainsFunc(messages, func(m events.Message) bool { return m.Body == "Remote desktop reply" && m.From == bKey })
	})
	// Each independently signed route is learned from a real phone-authored
	// exchange, then used without confusing either phone with its host.
	send(b, second, aKey, "Phone B introduces its return route")
	private := send(a, first, second.Guest.PublicKey, "Phone to phone across two hosts")
	messages, err := b.events.PhoneMessages(ctx, second.Credential, first.Guest.PublicKey)
	if err != nil || len(messages) != 1 || messages[0].ID != private.ID || messages[0].From != first.Guest.PublicKey {
		t.Fatal("remote phone inbox", messages, err)
	}
	root, err = b.events.Messages(ctx, first.Guest.PublicKey)
	if err != nil || len(root) != 2 || slices.ContainsFunc(root, func(m events.Message) bool { return m.ID == private.ID }) {
		t.Fatal("phone conversation leaked into desktop inbox", root, err)
	}
	// An unrelated author's valid SDK wrap still fails the old direct stream.
	foreign, err := identity.Open(filepath.Join(t.TempDir(), "foreign.key"))
	if err != nil {
		t.Fatal(err)
	}
	_, wrap, err := nip17.PrepareMessage(ctx, "wrong direct author", nil, foreign.Signer(), b.identity.NostrPublicKey(), nil)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(wrap)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.links.SendVia(ctx, "beacon", bKey, payload); !errors.Is(err, peerlinks.ErrRejected) {
		t.Fatal("direct author check weakened", err)
	}
	for _, runtime := range []*peerRuntime{a, b} {
		if counts := runtime.connections.Snapshot(); counts.Total == 0 || counts.Total > 32 || counts.Internet != 0 {
			t.Fatal("hosted flow bypassed shared LAN capacity", counts)
		}
	}
}
