package main

import (
	"bytes"
	"context"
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
}
