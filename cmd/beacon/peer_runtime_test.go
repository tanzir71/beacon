package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/platform/config"
)

func TestPeerRuntimeKeepsOneInstallationIdentity(t *testing.T) {
	directory := t.TempDir()
	configuration := config.Default()
	configuration.People.DisplayName = "Local operator"
	load := func() config.Config { return configuration }
	first, closeFirst, err := newPeerRuntime(directory, true, load)
	if err != nil {
		t.Fatal(err)
	}
	defer closeFirst()
	second, closeSecond, err := newPeerRuntime(directory, true, load)
	if err != nil {
		t.Fatal(err)
	}
	defer closeSecond()
	if first.identity.PeerID() != second.identity.PeerID() || first.identity.NostrPublicKey() != second.identity.NostrPublicKey() {
		t.Fatal("application restart replaced the installation identity")
	}
	people, err := first.people(context.Background())
	if err != nil || people.Identity.PublicKey != first.identity.NostrPublicKey().Hex() || people.Identity.Name != "Local operator" {
		t.Fatalf("local identity API = %#v, %v", people, err)
	}
	if first.links.Ready() || first.events.Ready() {
		t.Fatal("composition opened a service before Run")
	}
	keyPath := filepath.Join(directory, "identity.key")
	if err := os.WriteFile(keyPath, []byte("corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, cleanup, err := newPeerRuntime(directory, true, load); err == nil {
		cleanup()
		t.Fatal("invalid installation identity was silently replaced")
	}
	key, err := os.ReadFile(keyPath) // #nosec G304 -- test-owned temporary installation path.
	if err != nil || string(key) != "corrupt" {
		t.Fatalf("invalid key changed: %q %v", key, err)
	}
}

func TestPeerRuntimeHonorsAllowedPathFamilies(t *testing.T) {
	configuration := config.Default()
	runtime := &peerRuntime{allowLAN: true, config: func() config.Config { return configuration }}
	if !runtime.peerPathsAllowed() {
		t.Fatal("automatic mode rejected the LAN path")
	}
	configuration.Messages.DeliveryMode = "internet"
	if runtime.peerPathsAllowed() {
		t.Fatal("internet-only mode allowed Beacon LAN transport")
	}
	configuration.Messages.DeliveryMode = "beacon"
	if !runtime.peerPathsAllowed() {
		t.Fatal("beacon mode rejected its LAN transport")
	}
	configuration.Safety.Cautious = true
	if runtime.peerPathsAllowed() {
		t.Fatal("cautious mode allowed direct contact dialing")
	}
	configuration.Safety.Cautious = false
	configuration.Safety.MailboxOnly = true
	if runtime.peerPathsAllowed() {
		t.Fatal("mailbox-only mode allowed direct contact dialing")
	}
	configuration.Safety.MailboxOnly = false
	runtime.allowLAN = false
	if runtime.peerPathsAllowed() {
		t.Fatal("loopback-only app binding exposed a LAN peer host")
	}
}

func TestApplicationQueuesEncryptedMessageWithoutNetwork(t *testing.T) {
	configuration := config.Default()
	runtime, cleanup, err := newPeerRuntime(t.TempDir(), false, func() config.Config { return configuration })
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	recipient, err := identity.Open(filepath.Join(t.TempDir(), "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runtime.events.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("message service did not join")
		}
	})
	waitPeerCondition(t, runtime.events.Ready)
	message, err := runtime.send(ctx, recipient.NostrPublicKey().Hex(), "actual queued app message")
	if err != nil || message.Status != "queued" {
		t.Fatalf("send without network = %#v, %v", message, err)
	}
	messages, err := runtime.messages(ctx, recipient.NostrPublicKey().Hex())
	if err != nil || len(messages) != 1 || messages[0].Body != "actual queued app message" || messages[0].Status != "queued" {
		t.Fatalf("stored UI messages = %#v, %v", messages, err)
	}
}

func TestNetworkWorkerFailureCancelsAndJoinsSibling(t *testing.T) {
	canceled, release := make(chan struct{}), make(chan struct{})
	result := make(chan error, 1)
	go func() {
		result <- runNetworkWorkers(context.Background(), func(ctx context.Context) error {
			<-ctx.Done()
			close(canceled)
			<-release
			return nil
		}, func(context.Context) error { panic("injected network worker failure") })
	}()
	select {
	case <-canceled:
	case <-time.After(5 * time.Second):
		t.Fatal("failed worker did not cancel its sibling")
	}
	select {
	case err := <-result:
		t.Fatalf("Links returned before sibling cleanup: %v", err)
	default:
	}
	close(release)
	select {
	case err := <-result:
		if err == nil || !strings.Contains(err.Error(), "injected network worker failure") {
			t.Fatalf("worker fault lost: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Links did not join its sibling")
	}
}

func waitPeerCondition(t *testing.T, ready func() bool) {
	t.Helper()
	deadline, tick := time.NewTimer(5*time.Second), time.NewTicker(time.Millisecond)
	defer deadline.Stop()
	defer tick.Stop()
	for !ready() {
		select {
		case <-tick.C:
		case <-deadline.C:
			t.Fatal("application service did not become ready")
		}
	}
}
