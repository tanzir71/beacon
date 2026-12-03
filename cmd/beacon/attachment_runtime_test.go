package main

import (
	"bytes"
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/platform/config"
)

func TestAttachmentNativeRuntimeSmoke(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	start := func() *peerRuntime {
		t.Helper()
		configuration := config.Default()
		configuration.Discovery.MDNS = false
		configuration.Discovery.Tailscale = false
		runtime, cleanup, err := newPeerRuntime(t.TempDir(), true, func() config.Config { return configuration })
		if err != nil {
			t.Fatal(err)
		}
		owned, stop := context.WithCancel(ctx)
		done := make(chan error, 2)
		go func() { done <- runtime.runLinks(owned) }()
		go func() { done <- runtime.events.Run(owned) }()
		t.Cleanup(func() {
			stop()
			for range 2 {
				select {
				case err := <-done:
					if err != nil {
						t.Error(err)
					}
				case <-time.After(5 * time.Second):
					t.Error("attachment runtime did not join")
				}
			}
			cleanup()
		})
		waitPeerCondition(t, func() bool { return runtime.links.Ready() && runtime.events.Ready() && runtime.contacts.Ready() })
		return runtime
	}
	author, receiver := start(), start()
	if err := receiver.links.ConnectLAN(ctx, author.identity.PeerID().String(), author.links.Addresses()); err != nil {
		t.Fatal(err)
	}
	data := bytes.Repeat([]byte("native private attachment\x00\xff"), 1900)
	ref, err := author.events.StageAttachment(ctx, "native.bin", data)
	if err != nil {
		t.Fatal(err)
	}
	message, err := author.events.SendAttachments(ctx, receiver.identity.NostrPublicKey().Hex(), "A native file", []events.Attachment{ref})
	if err != nil {
		t.Fatal(err)
	}
	waitPeerCondition(t, func() bool {
		messages, err := receiver.events.Messages(ctx, author.identity.NostrPublicKey().Hex())
		return err == nil && len(messages) == 1 && messages[0].ID == message.ID && len(messages[0].Attachments) == 1
	})
	if err := receiver.events.FetchAttachment(ctx, message.ID, ref.ID); err != nil {
		t.Fatal("actual authenticated native stream", err)
	}
	got, err := receiver.events.ReadAttachment(ctx, message.ID, ref.ID)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("native attachment bytes", len(got), err)
	}
	join := func(runtime *peerRuntime, name string) events.PhoneSession {
		t.Helper()
		invite, err := runtime.events.IssuePhoneInvite(ctx)
		if err != nil {
			t.Fatal(err)
		}
		session, err := runtime.events.JoinPhone(ctx, invite.Token, name)
		if err != nil {
			t.Fatal(err)
		}
		return session
	}
	phoneA, phoneB := join(author, "Sender phone"), join(receiver, "Recipient phone")
	phoneRef, err := author.events.PhoneStageAttachment(ctx, phoneA.Credential, phoneA.CSRFToken, "guest-native.bin", data)
	if err != nil {
		t.Fatal(err)
	}
	toComputer, err := author.events.PhoneSendAttachments(ctx, phoneA.Credential, phoneA.CSRFToken, receiver.identity.NostrPublicKey().Hex(), "", []events.Attachment{phoneRef})
	if err != nil {
		t.Fatal(err)
	}
	waitPeerCondition(t, func() bool {
		values, err := receiver.events.Messages(ctx, phoneA.Guest.PublicKey)
		return err == nil && len(values) == 1 && values[0].ID == toComputer.ID
	})
	if err := receiver.events.FetchAttachment(ctx, toComputer.ID, phoneRef.ID); err != nil {
		t.Fatal("phone author native host route", err)
	}
	got, err = receiver.events.ReadAttachment(ctx, toComputer.ID, phoneRef.ID)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("native phone-to-computer file", err)
	}
	if _, err := receiver.events.PhoneSend(ctx, phoneB.Credential, phoneB.CSRFToken, author.identity.NostrPublicKey().Hex(), "Signed phone host introduction"); err != nil {
		t.Fatal(err)
	}
	waitPeerCondition(t, func() bool {
		route, err := author.events.HostedRoute(ctx, phoneB.Guest.PublicKey)
		return err == nil && route.Host == receiver.identity.NostrPublicKey().Hex()
	})
	toPhone, err := author.events.PhoneSendAttachments(ctx, phoneA.Credential, phoneA.CSRFToken, phoneB.Guest.PublicKey, "", []events.Attachment{phoneRef})
	if err != nil {
		t.Fatal(err)
	}
	waitPeerCondition(t, func() bool {
		values, err := receiver.events.PhoneMessages(ctx, phoneB.Credential, phoneA.Guest.PublicKey)
		return err == nil && len(values) == 1 && values[0].ID == toPhone.ID
	})
	request, _ := http.NewRequestWithContext(ctx, http.MethodGet, events.AttachmentPrefix+phoneA.Guest.PublicKey+"/"+toPhone.ID+"/"+phoneRef.ID+"/manifest", nil)
	response, err := receiver.links.RoundTripSiteHTTP(ctx, author.identity.NostrPublicKey().Hex(), request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusNotFound {
		t.Fatal("bare secured host borrowed a phone recipient", response.StatusCode)
	}
	if _, err := receiver.events.PhoneStartAttachmentFetch(ctx, phoneB.Credential, phoneB.CSRFToken, toPhone.ID, phoneRef.ID); err != nil {
		t.Fatal(err)
	}
	waitPeerCondition(t, func() bool {
		status, err := receiver.events.PhoneAttachmentStorage(ctx, phoneB.Credential)
		return err == nil && status.Job != nil && status.Job.State == "complete"
	})
	read, err := receiver.events.PhoneOpenAttachment(ctx, phoneB.Credential, phoneB.CSRFToken, toPhone.ID, phoneRef.ID)
	if err != nil {
		t.Fatal("native phone recipient proof", err)
	}
	defer read.Close()
	if read.File.Name != phoneRef.Name || !bytes.Equal(read.Data, data) {
		t.Fatal("native phone-to-phone bytes")
	}
}
