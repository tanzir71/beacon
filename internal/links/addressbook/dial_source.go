package addressbook

import (
	"context"
	"slices"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
)

type peerEpoch struct {
	recordID string
	ctx      context.Context
	cancel   context.CancelFunc
}

type dialObservationKey struct{}

// DialObservationAuthority retains the exact verified source of an admitted
// socket attempt after that attempt retires. It grants no socket/retry permission.
// Its original book epoch and expiry, rather than the short dial context, govern
// whether a completed network failure may still be used as reach evidence.
type DialObservationAuthority struct {
	source          context.Context
	public, address string
	expires         time.Time
}

// DialObservationSource can only retrieve a book-sealed admission from its own
// returned lease. Callers cannot manufacture one through exported route fields.
func DialObservationSource(lease context.Context) *DialObservationAuthority {
	if lease == nil {
		return nil
	}
	authority, _ := lease.Value(dialObservationKey{}).(*DialObservationAuthority)
	return authority
}

// Observation reads current source identity/endpoint/expiry without any I/O.
func (a *DialObservationAuthority) Observation(now time.Time) (string, string, time.Time) {
	if a == nil || a.source == nil || a.source.Err() != nil || !now.Before(a.expires) {
		return "", "", time.Time{}
	}
	return a.public, a.address, a.expires
}

// revokePeer runs under the book lock, only after a changed record commits.
func (b *Book) revokePeer(public string) {
	if epoch := b.peerEpochs[public]; epoch != nil {
		epoch.cancel()
		delete(b.peerEpochs, public)
	}
}

// AuthorizeAddressFor rechecks one exact signed address against this live book
// and current persisted retry immediately before transport I/O. Value copies
// share one claim per signed address. This is source authority only: the caller
// must still enforce path policy, address scope, connection and traffic limits.
// The returned connection lifetime is independent of the short operation.
func (r *DialReservation) AuthorizeAddressFor(ctx, lifetime context.Context, address string, now time.Time) (context.Context, context.CancelFunc, error) {
	return r.authorizeAddressFor(ctx, lifetime, address, now, false)
}

func (r *DialReservation) authorizeAddressFor(ctx, lifetime context.Context, address string, now time.Time, wan bool) (context.Context, context.CancelFunc, error) {
	started := time.Now()
	if !r.Granted() || r.book == nil || r.used == nil || !r.used.Load() || r.claims == nil || address == "" || len(address) > maxAddressSize {
		return nil, nil, ErrRecord
	}
	if err := lifetime.Err(); err != nil {
		return nil, nil, err
	}
	b := r.book
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return nil, nil, ErrClosed
	}
	if err := b.lifetime.Err(); err != nil {
		return nil, nil, err
	}
	at := now.UnixMilli()
	if !validWANTime(at) || at < r.state.LastAttempt || at-r.state.LastAttempt >= policy.Internet().AttemptMillis {
		return nil, nil, ErrRecord
	}
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, storeError(err)
	}
	defer func() { _ = tx.Rollback() }()
	var budget wanBudgetState
	if wan {
		budget, err = b.readWANBudget(ctx, tx)
		if err != nil {
			return nil, nil, err
		}
		at, err = budget.clock(at)
		if err != nil {
			return nil, nil, err
		}
		now = time.UnixMilli(at)
	}
	current, err := b.loadDialState(ctx, tx, r.state.PublicKey)
	if err != nil {
		return nil, nil, err
	}
	if current.RecordID != r.state.RecordID || current.LastAttempt != r.state.LastAttempt {
		return nil, nil, ErrRecord
	}
	var addresses []string
	var peerID string
	var expires time.Time
	var source context.Context
	if r.seed != nil {
		route, err := r.SeedAuthority(now)
		if err != nil {
			return nil, nil, err
		}
		if b.seedEpochs[route.ListKey] != route.epoch {
			return nil, nil, ErrSeedApproval
		}
		stored, exists, err := b.loadSeed(ctx, tx, route.ListKey)
		if err != nil {
			return nil, nil, err
		}
		if !exists || !stored.state.Enabled || stored.review.Digest != route.Digest {
			return nil, nil, ErrSeedApproval
		}
		addresses, peerID = route.Entry.Addresses, route.Entry.PeerID
		expires, source = time.Unix(route.ExpiresAt, 0), route.epoch.ctx
	} else {
		var encrypted string
		if err := tx.QueryRowContext(ctx, "SELECT payload FROM records WHERE public_key=?", r.state.PublicKey).Scan(&encrypted); err != nil {
			return nil, nil, storeError(err)
		}
		record, err := b.decrypt(ctx, r.state.PublicKey, encrypted)
		if err != nil {
			return nil, nil, err
		}
		if record.event.ID.Hex() != r.state.RecordID {
			return nil, nil, ErrRecord
		}
		if err := validAt(record.record, now); err != nil {
			return nil, nil, err
		}
		addresses, peerID = record.record.Addresses, record.record.PeerID
		expires = time.Unix(record.record.ExpiresAt, 0)
	}
	index := slices.Index(addresses, address+"/p2p/"+peerID)
	if index < 0 || index >= MaxAddresses || r.claims.Load()&(1<<index) != 0 {
		return nil, nil, ErrRecord
	}
	if err := r.checkAdmissionTime(started, now, expires); err != nil {
		return nil, nil, err
	}
	if wan {
		ip, valid := directWANAddress(address)
		if !valid {
			return nil, nil, ErrRecord
		}
		if err := budget.admit(ip, at); err != nil {
			return nil, nil, err
		}
		budget.PeerHistory = true
		if err := b.writeWANBudget(ctx, tx, budget); err != nil {
			return nil, nil, err
		}
	}
	// A failed commit cannot make a socket claim reusable. All callers and
	// copies, across both LAN and WAN admission, share this book-locked marker.
	r.claims.Or(1 << index)
	if err := tx.Commit(); err != nil {
		return nil, nil, storeError(err)
	}
	// Waiting for the store and verifying signatures cannot buy a longer retry
	// window or source lifetime. Preserve the caller's clock plus elapsed time.
	if err := r.checkAdmissionTime(started, now, expires); err != nil {
		return nil, nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if source == nil {
		source = b.peerSource(r.state.PublicKey, r.state.RecordID)
	}
	lease, cancel := context.WithDeadline(lifetime, started.Add(expires.Sub(now)))
	stop := context.AfterFunc(source, cancel)
	if err := lease.Err(); err != nil {
		stop()
		cancel()
		return nil, nil, err
	}
	if err := source.Err(); err != nil {
		stop()
		cancel()
		return nil, nil, err
	}
	deadline, _ := lease.Deadline()
	lease = context.WithValue(lease, dialObservationKey{}, &DialObservationAuthority{source: source, public: r.state.PublicKey, address: address, expires: deadline})
	return lease, func() { stop(); cancel() }, nil
}

func (r *DialReservation) checkAdmissionTime(started, now, expires time.Time) error {
	checkedAt := now.Add(time.Since(started))
	if checkedAt.UnixMilli()-r.state.LastAttempt >= policy.Internet().AttemptMillis {
		return ErrRecord
	}
	if !checkedAt.Before(expires) {
		return ErrExpired
	}
	return nil
}
