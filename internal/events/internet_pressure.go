package events

import (
	"context"
	"errors"

	"fiatjaf.com/nostr"
)

const (
	internetClassTerminal uint8 = iota + 1
	internetClassReceipt
	internetClassMessage
)

type internetDeferredError struct{ class uint8 }

func (*internetDeferredError) Error() string        { return ErrBusy.Error() }
func (*internetDeferredError) Unwrap() error        { return ErrBusy }
func (*internetDeferredError) Is(target error) bool { return target == errInternetDeferred }

var errInternetDeferred = &internetDeferredError{}

func internetPacketClass(rumor nostr.Event) uint8 {
	if isReceiptCompletion(rumor) {
		return internetClassTerminal
	}
	if isReceipt(rumor) {
		return internetClassReceipt
	}
	return internetClassMessage
}

// Called only AFTER the complete receive boundary authenticated and bound this
// packet, and its admission transaction rolled back. This retains discovery,
// never chat, delivery evidence, reply work or a consumed-set checkpoint.
func (s *Service) deferInternet(ctx context.Context, a *invocation, endpoint string, event, rumor nostr.Event, cause error, owners ...string) error {
	if endpoint == "" || !errors.Is(cause, ErrBusy) {
		return cause
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := commitCheckpoint(tx, s.internetCheckpointState(ctx, endpoint, event, rumor, true, owners...)); err != nil {
		return err
	}
	return &internetDeferredError{class: internetPacketClass(rumor)}
}

func (s *Service) internetRecoveryAdmissionFor(ctx context.Context, scope *invocation) (receipts, terminals int, err error) {
	a, ctx, release, err := s.acquireFor(ctx, scope)
	if err != nil {
		return 0, 0, err
	}
	defer release()
	err = a.db.QueryRowContext(ctx, "SELECT (SELECT coalesce(sum(pending),0) FROM receipt_outbox)+(SELECT coalesce(sum(receipt_pending),0) FROM phone_messages),(SELECT coalesce(sum(pending),0) FROM receipt_completions)+(SELECT coalesce(sum(completion_pending),0) FROM phone_messages)").Scan(&receipts, &terminals)
	return receipts, terminals, err
}
