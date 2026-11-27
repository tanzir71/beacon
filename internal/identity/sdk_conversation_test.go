package identity

import (
	"bytes"
	"crypto/sha256"
	"sync"
	"testing"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip44"
	"github.com/btcsuite/btcd/btcec/v2"
	"golang.org/x/crypto/hkdf"
)

// Retain the SDK's original two-result constructor as an independent reference.
// Both constructors use the same library private-key representation; deriving
// and discarding its public key is unnecessary for the shared-secret operation.
func originalSDKConversationKey(secret [32]byte, peer nostr.PubKey) [32]byte {
	private, _ := btcec.PrivKeyFromBytes(secret[:])
	public, err := btcec.ParsePubKey(append([]byte{2}, peer[:]...))
	if err != nil {
		panic(err) // All reference inputs below are public, valid fixtures.
	}
	shared := btcec.GenerateSharedSecret(private, public)
	return [32]byte(hkdf.Extract(sha256.New, shared, []byte("nip44-v2")))
}

func TestSDKConversationKeyPreservesLibraryReferenceAndConcurrentUse(t *testing.T) {
	var workers sync.WaitGroup
	for _, scalar := range []byte{1, 3, 7, 253} {
		secret := [32]byte{31: scalar} // Public fixture scalar, never installation material.
		peer := nostr.GetPublicKey([32]byte{30: scalar, 31: 9})
		want := originalSDKConversationKey(secret, peer)
		for range 2 {
			workers.Go(func() {
				got, err := nip44.GenerateConversationKey(peer, secret)
				if err != nil || got != want {
					t.Error("SDK conversation key changed from the library reference", err)
					return
				}
				nonce := bytes.Repeat([]byte{scalar}, 32)
				ciphertext, err := nip44.Encrypt("conversation constructor regression", want, nip44.WithCustomNonce(nonce))
				if err != nil {
					t.Error(err)
					return
				}
				plain, err := nip44.Decrypt(ciphertext, got)
				if err != nil || plain != "conversation constructor regression" {
					t.Error("original library conversation key lost ciphertext interoperability", err)
				}
			})
		}
	}
	workers.Wait()
	peer := nostr.GetPublicKey([32]byte{31: 7})
	for _, secret := range [][32]byte{{}, [32]byte(bytes.Repeat([]byte{255}, 32))} {
		if _, err := nip44.GenerateConversationKey(peer, secret); err == nil {
			t.Fatal("invalid private scalar became accepted")
		}
	}
	if _, err := nip44.GenerateConversationKey(nostr.PubKey(bytes.Repeat([]byte{255}, 32)), [32]byte{31: 3}); err == nil {
		t.Fatal("invalid receiver point became accepted")
	}
}

func BenchmarkSDKConversationKeyConstruction(b *testing.B) {
	secret := [32]byte{31: 3}
	peer := nostr.GetPublicKey([32]byte{31: 7})
	want := originalSDKConversationKey(secret, peer)
	for _, name := range []string{"original-constructor", "sdk"} {
		b.Run(name, func(b *testing.B) {
			for range b.N {
				var got [32]byte
				var err error
				if name == "original-constructor" {
					got = originalSDKConversationKey(secret, peer)
				} else {
					got, err = nip44.GenerateConversationKey(peer, secret)
				}
				if err != nil || got != want {
					b.Fatal("conversation key changed", err)
				}
			}
		})
	}
}
