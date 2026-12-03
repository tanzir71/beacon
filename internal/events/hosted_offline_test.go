package events

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestOfflineHostedEndorsementSmoke(t *testing.T) {
	a := NewService(Options{Identity: newIdentity(t), DatabasePath: filepath.Join(t.TempDir(), "a.db")})
	b := NewService(Options{Identity: newIdentity(t), DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	start(t, a)
	start(t, b)
	phone := joinMessagePhone(t, a, "Offline signing actor")
	if _, err := a.PhoneSend(t.Context(), phone.Credential, phone.CSRFToken, b.options.Identity.NostrPublicKey().Hex(), "private queued phone message"); err != nil {
		t.Fatal(err)
	}
	metadata, err := a.ExportOfflineHosted(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.ImportOfflineHosted(t.Context(), newIdentity(t).NostrPublicKey().Hex(), metadata); err == nil {
		t.Fatal("another manifest signer endorsed the phone's host")
	}
	if _, known, err := b.HostedHost(t.Context(), phone.Guest.PublicKey); err != nil || known {
		t.Fatal("invalid endorsement changed routing", known, err)
	}
	var set offlineHostedSet
	if json.Unmarshal(metadata, &set) != nil || len(set.Claims) != 1 {
		t.Fatal("metadata")
	}
	set.Claims[0].Content += " "
	tampered, _ := json.Marshal(set)
	if _, err := b.ImportOfflineHosted(t.Context(), a.options.Identity.NostrPublicKey().Hex(), tampered); err == nil {
		t.Fatal("modified phone assertion accepted")
	}
	if count, err := b.ImportOfflineHosted(t.Context(), a.options.Identity.NostrPublicKey().Hex(), metadata); err != nil || count != 1 {
		t.Fatal("valid dual endorsement", count, err)
	}
	if count, err := b.ImportOfflineHosted(t.Context(), a.options.Identity.NostrPublicKey().Hex(), metadata); err != nil || count != 0 {
		t.Fatal("metadata replay changed facts", count, err)
	}
	if records, err := b.Messages(t.Context(), phone.Guest.PublicKey); err != nil || len(records) != 0 {
		t.Fatal("routing metadata became chat", records, err)
	}
}
