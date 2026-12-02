package invite

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/addressbook"
)

func TestSpokenHandshakeSmoke(t *testing.T) {
	id, err := identity.Open(filepath.Join(t.TempDir(), "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Truncate(time.Second)
	r := addressbook.Record{PublicKey: id.NostrPublicKey().Hex(), PeerID: id.PeerID().String(), Addresses: []string{"/ip4/192.168.1.2/tcp/4001/p2p/" + id.PeerID().String()}, IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix()}
	wire, err := addressbook.Sign(t.Context(), id, r, now)
	if err != nil {
		t.Fatal(err)
	}
	words, err := GenerateWords()
	if err != nil {
		t.Fatal(err)
	}
	if len(spokenWords) != 2048 {
		t.Fatal("vocabulary size")
	}
	if normalized, err := NormalizeWords(strings.ToUpper(strings.ReplaceAll(words, " ", "-"))); err != nil || normalized != words {
		t.Fatal("spelling normalization", err)
	}
	for _, mode := range []string{"correct", "wrong-word", "wrong-lighthouse", "expired"} {
		t.Run(mode, func(t *testing.T) {
			sender, err := NewSpokenSender(t.Context(), words, strings.Repeat("ab", 32), wire, now)
			if err != nil {
				t.Fatal(err)
			}
			defer sender.Close()
			phrase, lighthouse := words, strings.Repeat("ab", 32)
			if mode == "wrong-word" {
				parts := strings.Fields(words)
				parts[2] = "abandon"
				if parts[2] == strings.Fields(words)[2] {
					parts[2] = "ability"
				}
				phrase = strings.Join(parts, " ")
			}
			if mode == "wrong-lighthouse" {
				lighthouse = strings.Repeat("cd", 32)
			}
			receiver, ke1, err := NewSpokenReceiver(phrase, lighthouse)
			if err != nil {
				t.Fatal(err)
			}
			defer receiver.Close()
			when := now
			if mode == "expired" {
				when = now.Add(SpokenLifetime)
			}
			ke2, err := sender.Challenge(ke1, when)
			if mode == "expired" {
				if err == nil || len(ke2) != 0 {
					t.Fatal("expired phrase answered")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			ke3, err := receiver.Confirm(context.Background(), ke2)
			if mode != "correct" {
				if err == nil || len(ke3) != 0 {
					t.Fatal("wrong secret/binding confirmed")
				}
				if body, err := sender.Seal(make([]byte, 64), now); err == nil || len(body) != 0 {
					t.Fatal("failed PAKE disclosed invitation")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			sealed, err := sender.Seal(ke3, now)
			if err != nil || bytes.Contains(sealed, []byte(r.PublicKey)) {
				t.Fatal("sealed invitation", err)
			}
			got, err := receiver.Open(sealed, now)
			if err != nil || !bytes.Equal(got, wire) {
				t.Fatal("signed invitation round trip", err)
			}
			if replay, err := sender.Seal(ke3, now); err == nil || len(replay) != 0 {
				t.Fatal("one-use sender replayed")
			}
		})
	}
}
