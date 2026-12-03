package internet_test

import (
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestOwnedPhoneInternetRecoverySmoke(t *testing.T) {
	hub := &historyFixture{stored: make(map[nostr.ID]nostr.Event), forwardLive: true, heldRecipients: true}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hub.serve(t, w, r) }))
	t.Cleanup(server.Close)
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	endpoint := strings.Replace(server.URL, "https:", "wss:", 1) + "/inbox/"
	var capacities []*policy.ConnectionBudget
	create := func(id *identity.Identity, database string, online bool) *events.Service {
		options := events.Options{Identity: id, DatabasePath: database}
		if online {
			book, _ := internet.ApprovedFixtureRoute(t, endpoint)
			capacity := policy.NewConnectionBudget()
			capacities = append(capacities, capacity)
			options.Internet = &events.InternetOptions{Sources: book, Transport: internet.NewFixtureTransport(book, capacity, policy.NewTrafficBudget(), roots, func() bool { return true }), KeepaliveAllowed: func() bool { return false }}
		}
		return events.NewService(options)
	}
	join := func(store *events.Service, name string) events.PhoneSession {
		t.Helper()
		invitation, err := store.IssuePhoneInvite(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		session, err := store.JoinPhone(t.Context(), invitation.Token, name)
		if err != nil {
			t.Fatal(err)
		}
		return session
	}
	wait := func(condition func() bool) {
		t.Helper()
		deadline := time.Now().Add(8 * time.Second)
		for !condition() {
			if time.Now().After(deadline) {
				t.Fatal("phone WSS flow did not settle")
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	a, b := fixtureIdentity(t), fixtureIdentity(t)
	database := filepath.Join(t.TempDir(), "recipient.db")
	receiver := create(b, database, false)
	stopReceiver := runHistoryStore(t, receiver)
	bPhone := join(receiver, "Offline recipient phone")
	stopReceiver()
	senderDatabase := filepath.Join(t.TempDir(), "sender.db")
	sender := create(a, senderDatabase, true)
	stopSender := runHistoryStore(t, sender)
	waitInternetRuntime(t, sender, func(status events.InternetStatus) bool { return status.Ready == 1 && status.Reconciled == 1 })
	// Joining after the connection/reconciliation must update that same socket.
	aPhone := join(sender, "Connected sender phone")
	wait(func() bool {
		hub.mu.Lock()
		defer hub.mu.Unlock()
		for _, keys := range hub.subscribers {
			if slices.Contains(keys, aPhone.Guest.PublicKey) {
				return len(keys) == 2 && slices.Contains(keys, a.NostrPublicKey().Hex())
			}
		}
		return false
	})
	message, err := sender.PhoneSend(t.Context(), aPhone.Credential, aPhone.CSRFToken, bPhone.Guest.PublicKey, "phone-owned retained Internet delivery")
	if err != nil {
		t.Fatal(err)
	}
	var original nostr.ID
	wait(func() bool {
		hub.mu.Lock()
		defer hub.mu.Unlock()
		for _, event := range hub.stored {
			if event.Tags.ContainsAny("p", []string{bPhone.Guest.PublicKey}) {
				original = event.ID
				return true
			}
		}
		return false
	})
	if messages, err := sender.PhoneMessages(t.Context(), aPhone.Credential, bPhone.Guest.PublicKey); err != nil || len(messages) != 1 || messages[0].Status != "queued" || len(messages[0].Receipts) != 0 || messages[0].Mailbox != "" {
		t.Fatal("public OK claimed recipient delivery/retention", messages, err)
	}
	// The same held key/session survives the store restart; retained-set recovery
	// must fetch the missed original before live receipt/terminal exchange.
	receiver = create(b, database, true)
	stopReceiver = runHistoryStore(t, receiver)
	wait(func() bool {
		messages, err := sender.PhoneMessages(t.Context(), aPhone.Credential, bPhone.Guest.PublicKey)
		if err != nil || len(messages) != 1 || messages[0].ID != message.ID || messages[0].Status != "delivered" || messages[0].FirstPath != events.PathInternet || len(messages[0].Receipts) != 1 {
			return false
		}
		left, err := sender.OfflineEvents(t.Context())
		if err != nil || len(left) != 0 {
			return false
		}
		right, err := receiver.OfflineEvents(t.Context())
		return err == nil && len(right) == 0
	})
	if messages, err := receiver.PhoneMessages(t.Context(), bPhone.Credential, aPhone.Guest.PublicKey); err != nil || len(messages) != 1 || messages[0].From != aPhone.Guest.PublicKey || messages[0].To != bPhone.Guest.PublicKey || messages[0].ID != message.ID || messages[0].Path != "internet" {
		t.Fatal("phone-owned received conversation", messages, err)
	}
	hub.mu.Lock()
	fetched := slices.Contains(hub.fetched, original)
	hub.mu.Unlock()
	if !fetched {
		t.Fatal("missed phone packet was not recovered through SDK retained-set fetch")
	}
	for _, pair := range []struct {
		store *events.Service
		peer  string
	}{{sender, bPhone.Guest.PublicKey}, {receiver, aPhone.Guest.PublicKey}} {
		if messages, err := pair.store.Messages(t.Context(), pair.peer); err != nil || len(messages) != 0 {
			t.Fatal("phone WSS message leaked into desktop inbox", messages, err)
		}
		if status := pair.store.InternetStatus(); status.Active != 1 || status.Ready != 1 || status.Attempts != 1 {
			t.Fatal("phone added/restarted a source connection", status)
		}
	}
	stopReceiver()
	stopSender()
	for _, capacity := range capacities {
		if state := capacity.Snapshot(); state.Total != 0 || state.Internet != 0 {
			t.Fatal("phone WSS owner returned before joining sockets", state)
		}
	}
	for _, pair := range []struct {
		id          *identity.Identity
		database    string
		session     events.PhoneSession
		peer        string
		checkpoints int
	}{{a, senderDatabase, aPhone, bPhone.Guest.PublicKey, 1}, {b, database, bPhone, aPhone.Guest.PublicKey, 2}} {
		store := create(pair.id, pair.database, false)
		runHistoryStore(t, store)
		if messages, err := store.PhoneMessages(t.Context(), pair.session.Credential, pair.peer); err != nil || len(messages) != 1 || messages[0].ID != message.ID || messages[0].Status != "delivered" {
			t.Fatal("restart lost verified phone delivery", messages, err)
		}
		if inventory, err := store.InternetInventory(t.Context(), endpoint); err != nil || len(inventory) != pair.checkpoints {
			t.Fatal("restart lost source-bound original/control consumption", inventory, err)
		}
		if pending, err := store.OfflineEvents(t.Context()); err != nil || len(pending) != 0 {
			t.Fatal("restart rearmed consumed phone work", len(pending), err)
		}
	}
}
