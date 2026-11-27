package events

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip59"
)

// Count real SDK work to prevent generating an unused self-addressed envelope.
type countedRecipientSigner struct {
	nostr.Keyer
	signs, encrypts, decrypts int
}

func (s *countedRecipientSigner) SignEvent(ctx context.Context, event *nostr.Event) error {
	s.signs++
	return s.Keyer.SignEvent(ctx, event)
}

func (s *countedRecipientSigner) Encrypt(ctx context.Context, content string, recipient nostr.PubKey) (string, error) {
	s.encrypts++
	return s.Keyer.Encrypt(ctx, content, recipient)
}

func (s *countedRecipientSigner) Decrypt(ctx context.Context, content string, sender nostr.PubKey) (string, error) {
	s.decrypts++
	return s.Keyer.Decrypt(ctx, content, sender)
}

func TestRecipientMessageUsesOneSDKEnvelopeAndPreservesAuthenticatedRumor(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	signer := &countedRecipientSigner{Keyer: a.Signer()}
	input := nostr.Tags{{"nonce", "genuine-recipient-construction"}}
	before := nostr.Tags{{"nonce", "genuine-recipient-construction"}}
	rumor, wrap, err := prepareRecipientMessage(t.Context(), "genuine one-recipient SDK message", input, signer, b.NostrPublicKey())
	if err != nil || signer.signs != 1 || signer.encrypts != 1 || signer.decrypts != 0 {
		t.Fatal("unused self envelope or local unwrap repeated cryptographic work", signer.signs, signer.encrypts, signer.decrypts, err)
	}
	if !reflect.DeepEqual(input, before) || rumor.Kind != nostr.KindDirectMessage || rumor.PubKey != a.NostrPublicKey() || rumor.ID != rumor.GetID() || rumor.Sig != [64]byte{} || !reflect.DeepEqual(rumor.Tags, nostr.Tags{{"nonce", before[0][1]}, {"p", b.NostrPublicKey().Hex()}}) {
		t.Fatal("NIP-17 rumor shape or caller tags changed", rumor)
	}
	if wrap.Kind != nostr.KindGiftWrap || wrap.ID != wrap.GetID() || !wrap.VerifySignature() || !hasRecipient(wrap.Tags, b.NostrPublicKey()) {
		t.Fatal("SDK did not produce a valid recipient envelope")
	}
	got, err := nip59.GiftUnwrap(wrap, func(pub nostr.PubKey, ciphertext string) (string, error) {
		return b.Signer().Decrypt(t.Context(), ciphertext, pub)
	})
	if err != nil || !reflect.DeepEqual(got, rumor) {
		t.Fatal("recipient SDK could not authenticate the complete original rumor", err)
	}
	input[0][1] = "caller mutation"
	if rumor.Tags[0][1] != before[0][1] {
		t.Fatal("caller retained a reference into prepared rumor tags")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := prepareRecipientMessage(ctx, "canceled", nil, signer, b.NostrPublicKey()); !errors.Is(err, context.Canceled) || signer.signs != 1 || signer.encrypts != 1 || signer.decrypts != 0 {
		t.Fatal("canceled preparation performed more cryptographic work", err)
	}
}
