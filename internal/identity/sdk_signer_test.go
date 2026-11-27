//go:build !libsecp256k1

package identity

import (
	"encoding/hex"
	"sync"
	"testing"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/keyer"
	"github.com/btcsuite/btcd/btcec/v2/schnorr"
)

func TestRetainedSDKSignerPreservesOriginalSignedEventAndConcurrentUse(t *testing.T) {
	// Public scalar and exact output captured from the unchanged SDK Event.Sign.
	secret := [32]byte{31: 3}
	sign := nostr.NewEventSigner(secret)
	const expectedID = "5e5fa50fa6e9a14acb95c13b60f47e22c1858bf9f3c75b63927d1867d0813694"
	const expectedKey = "f9308a019258c31049344f85f89d5229b531c845836f99b08601f113bce036f9" // #nosec G101 -- Public golden-vector key, never installation secret material.
	const expectedSignature = "bf28029e2f7a67f45bb909999e2e22212b565afad4fb1044c9995952a905ad550e13d92932211678c757643b25e0d70b02c517811af1e6cb3e8290c496d09751"
	check := func(sign func(*nostr.Event) error) {
		event := nostr.Event{Kind: 1, CreatedAt: 1, Content: "prepared SDK signer regression"}
		if err := sign(&event); err != nil {
			t.Error(err)
			return
		}
		if event.Tags == nil || event.ID.Hex() != expectedID || event.PubKey.Hex() != expectedKey || hex.EncodeToString(event.Sig[:]) != expectedSignature {
			t.Error("retaining the SDK key changed the original signed event")
			return
		}
		publicKey, keyErr := schnorr.ParsePubKey(event.PubKey[:])
		signature, signatureErr := schnorr.ParseSignature(event.Sig[:])
		if keyErr != nil || signatureErr != nil || !signature.Verify(event.ID[:], publicKey) || !event.VerifySignature() {
			t.Error("retained SDK signer lost independent BIP-340 verification", keyErr, signatureErr)
		}
	}
	check(sign)
	plain := keyer.NewPlainKeySigner(secret)
	check(func(event *nostr.Event) error { return plain.SignEvent(t.Context(), event) })
	var workers sync.WaitGroup
	for range 8 {
		workers.Go(func() {
			check(sign)
			check(func(event *nostr.Event) error { return plain.SignEvent(t.Context(), event) })
		})
	}
	workers.Wait()
}

func BenchmarkSDKSigningKeyPreparation(b *testing.B) {
	secret := [32]byte{31: 3} // Public benchmark scalar, never installation key material.
	for _, name := range []string{"direct-event", "retained-signer"} {
		b.Run(name, func(b *testing.B) {
			plain := keyer.NewPlainKeySigner(secret)
			b.ResetTimer()
			for range b.N {
				event := nostr.Event{Kind: 1, CreatedAt: 1, Content: "prepared SDK signer regression"}
				var err error
				if name == "direct-event" {
					err = event.Sign(secret)
				} else {
					err = plain.SignEvent(b.Context(), &event)
				}
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
