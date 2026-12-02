package addressbook

import (
	"context"
	"time"
)

// AuthorizePeerRecordFor retains the exact latest authentic stored record as
// a revocable source lease. It grants neither exposure nor an outbound dial:
// callers separately require session consent, authenticated identity/address
// binding, current path policy and all socket/resource limits.
func (b *Book) AuthorizePeerRecordFor(ctx, lifetime context.Context, wire []byte, now time.Time) (context.Context, context.CancelFunc, error) {
	started := time.Now()
	candidate, err := decodeRecord(wire)
	if err != nil {
		return nil, nil, err
	}
	if err := validAt(candidate.record, now); err != nil {
		return nil, nil, err
	}
	if err := lifetime.Err(); err != nil {
		return nil, nil, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return nil, nil, ErrClosed
	}
	if err := b.lifetime.Err(); err != nil {
		return nil, nil, err
	}
	var encrypted string
	if err := b.db.QueryRowContext(ctx, "SELECT payload FROM records WHERE public_key=?", candidate.record.PublicKey).Scan(&encrypted); err != nil {
		return nil, nil, storeError(err)
	}
	current, err := b.decrypt(ctx, candidate.record.PublicKey, encrypted)
	if err != nil {
		return nil, nil, err
	}
	if current.event.ID != candidate.event.ID {
		return nil, nil, ErrRecord
	}
	if err := validAt(current.record, now.Add(time.Since(started))); err != nil {
		return nil, nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	parent := b.peerSource(current.record.PublicKey, current.event.ID.Hex())
	lease, cancel := context.WithDeadline(lifetime, started.Add(time.Unix(current.record.ExpiresAt, 0).Sub(now)))
	stop := context.AfterFunc(parent, cancel)
	if err := parent.Err(); err != nil {
		stop()
		cancel()
		return nil, nil, err
	}
	if err := lease.Err(); err != nil {
		stop()
		cancel()
		return nil, nil, err
	}
	return lease, func() { stop(); cancel() }, nil
}

// The book lock protects the epoch map; retained records bound it to MaxRecords.
func (b *Book) peerSource(public, recordID string) context.Context {
	if b.peerEpochs == nil {
		b.peerEpochs = make(map[string]*peerEpoch)
	}
	epoch := b.peerEpochs[public]
	if epoch == nil || epoch.recordID != recordID {
		b.revokePeer(public)
		parent, cancel := context.WithCancel(b.lifetime)
		epoch = &peerEpoch{recordID: recordID, ctx: parent, cancel: cancel}
		b.peerEpochs[public] = epoch
	}
	return epoch.ctx
}
