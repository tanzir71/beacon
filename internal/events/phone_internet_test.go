package events

import (
	"path/filepath"
	"testing"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip17"
)

func TestPhoneInternetCheckpointSmoke(t *testing.T) {
	owner, sender := newIdentity(t), newIdentity(t)
	database := filepath.Join(t.TempDir(), "phone-internet.db")
	store := NewService(Options{Identity: owner, DatabasePath: database})
	stop := start(t, store)
	phone := joinMessagePhone(t, store, "Internet recipient")
	public, err := nostr.PubKeyFromHex(phone.Guest.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	_, event, err := nip17.PrepareMessage(t.Context(), "held phone source checkpoint", nil, sender.Signer(), public, nil)
	if err != nil {
		t.Fatal(err)
	}
	packet, _ := event.MarshalJSON()
	const first, second = "wss://phone.example/one", "wss://phone.example/two"
	for range 2 {
		if err := store.ReceiveInternet(t.Context(), first, packet); err != nil {
			t.Fatal("phone did not consume its source-bound packet", err)
		}
	}
	if inventory, err := store.InternetInventory(t.Context(), first); err != nil || len(inventory) != 1 || inventory[0].ID != event.ID {
		t.Fatal("phone source checkpoint", inventory, err)
	}
	if inventory, err := store.InternetInventory(t.Context(), second); err != nil || len(inventory) != 0 {
		t.Fatal("foreign source inherited consumption", inventory, err)
	}
	if messages, err := store.PhoneMessages(t.Context(), phone.Credential, sender.NostrPublicKey().Hex()); err != nil || len(messages) != 1 || messages[0].Path != "internet" || messages[0].From != sender.NostrPublicKey().Hex() {
		t.Fatal("phone author/arrival/isolation", messages, err)
	}
	if messages, err := store.Messages(t.Context(), sender.NostrPublicKey().Hex()); err != nil || len(messages) != 0 {
		t.Fatal("phone Internet packet entered desktop inbox", messages, err)
	}
	foreign := newIdentity(t)
	_, foreignEvent, err := nip17.PrepareMessage(t.Context(), "not a held identity", nil, sender.Signer(), foreign.NostrPublicKey(), nil)
	if err != nil {
		t.Fatal(err)
	}
	unknown, _ := foreignEvent.MarshalJSON()
	if err := store.ReceiveInternet(t.Context(), first, unknown); err == nil {
		t.Fatal("unheld recipient acquired an Internet checkpoint")
	}
	if inventory, err := store.InternetInventory(t.Context(), first); err != nil || len(inventory) != 1 {
		t.Fatal("foreign recipient altered committed source set", inventory, err)
	}
	store.mu.Lock()
	oldScope := store.active
	store.mu.Unlock()
	stop()
	restarted := NewService(Options{Identity: owner, DatabasePath: database})
	start(t, restarted)
	if err := restarted.receiveInternetFor(t.Context(), first, packet, oldScope); err == nil {
		t.Fatal("retired Internet owner borrowed a new store invocation")
	}
	if err := restarted.ReceiveInternet(t.Context(), second, packet); err != nil {
		t.Fatal("restart could not replay phone packet independently at second source", err)
	}
	for _, endpoint := range []string{first, second} {
		if inventory, err := restarted.InternetInventory(t.Context(), endpoint); err != nil || len(inventory) != 1 || inventory[0].ID != event.ID {
			t.Fatal("restart/source lost phone consumption", inventory, err)
		}
	}
	if messages, err := restarted.PhoneMessages(t.Context(), phone.Credential, sender.NostrPublicKey().Hex()); err != nil || len(messages) != 1 {
		t.Fatal("restart/replay duplicated phone chat", messages, err)
	}
}
