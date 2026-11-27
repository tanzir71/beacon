package events

import (
	"context"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip59"
)

// prepareRecipientMessage uses the SDK's NIP-17 rumor layout and NIP-59 gift
// wrapping for the one recipient this store actually queues. The local Message
// record is already SDK-encrypted to self; constructing and unwrapping another
// self-addressed envelope to recover its own metadata adds no delivery evidence.
func prepareRecipientMessage(ctx context.Context, content string, tags nostr.Tags, signer nostr.Keyer, recipient nostr.PubKey) (nostr.Event, nostr.Event, error) {
	if err := ctx.Err(); err != nil {
		return nostr.Event{}, nostr.Event{}, err
	}
	pub, err := signer.GetPublicKey(ctx)
	if err != nil {
		return nostr.Event{}, nostr.Event{}, err
	}
	owned := make(nostr.Tags, 0, len(tags)+1)
	for _, tag := range tags {
		owned = append(owned, append(nostr.Tag(nil), tag...))
	}
	owned = append(owned, nostr.Tag{"p", recipient.Hex()})
	rumor := nostr.Event{Kind: nostr.KindDirectMessage, Content: content, Tags: owned, CreatedAt: nostr.Now(), PubKey: pub}
	rumor.ID = rumor.GetID()
	wrap, err := nip59.GiftWrap(rumor, recipient, func(plain string) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		return signer.Encrypt(ctx, plain, recipient)
	}, func(event *nostr.Event) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return signer.SignEvent(ctx, event)
	}, nil)
	return rumor, wrap, err
}
