package events

import (
	"context"
	"time"

	"fiatjaf.com/nostr"
)

// Run alone consumes hints and owns retry scheduling. Do not reset failure
// attempts or transport retry/approval ledgers. Actual offers still recheck the
// current policy and independently owned source/connection/traffic admission.
func (a *invocation) wakePeerDelivery(ctx context.Context, public string) error {
	key, err := nostr.PubKeyFromHex(public)
	if err != nil {
		return nil
	}
	_, err = a.db.ExecContext(ctx, "UPDATE messages SET next=min(next,?) WHERE outgoing=1 AND status='queued' AND peer=? AND attempts=0", time.Now().UnixMilli(), key.Hex())
	return err
}
