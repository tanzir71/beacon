package events

import (
	"context"
	"errors"
)

type pathProgressKey struct{}

type deliveryCallback = func(context.Context, string, []byte) (DeliveryResult, error)

// One logical Internet lane offers both concrete backends. It retains ownership
// of both callbacks while reporting the first actual device proof immediately.
// Public forwarding acceptance alone never produces that proof.
func combineInternetDelivery(peer, public deliveryCallback) deliveryCallback {
	return func(ctx context.Context, recipient string, payload []byte) (DeliveryResult, error) {
		paths := []DeliveryPath{{Kind: PathInternet, Deliver: peer}, {Kind: PathInternet, Deliver: public}}
		results, join := startPathOffers(ctx, paths, recipient, payload)
		defer join()
		var combined DeliveryResult
		var failures error
		for range paths {
			value := <-results
			combined.Accepted = combined.Accepted || value.result.Accepted
			combined.internetAccepted = combined.internetAccepted || value.err == nil && value.result.internetAccepted
			if value.err == nil && value.result.Acknowledged {
				combined.Accepted, combined.Acknowledged = true, true
				if report, ok := ctx.Value(pathProgressKey{}).(func()); ok {
					report()
				}
			}
			failures = errors.Join(failures, value.err)
		}
		if combined.Accepted || combined.Acknowledged {
			return combined, nil
		}
		return combined, failures
	}
}
