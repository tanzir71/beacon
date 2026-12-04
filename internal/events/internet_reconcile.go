package events

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip77"
	"fiatjaf.com/nostr/nip77/negentropy"
	"fiatjaf.com/nostr/nip77/negentropy/storage/vector"
	"github.com/coder/websocket"
	"github.com/tanzir71/beacon/internal/links/internet"
)

const internetReconcileBytes = 4096
const internetReconcileRounds = 256

var errInternetHistoryUnsupported = errors.New("retained-set reconciliation is unavailable on this connection")

// Recognize an explicit disabled capability only. Authentication, malformed
// responses, blocked queries and incomplete sets retain their existing failure
// semantics. A generic NOTICE cannot qualify or disable a history snapshot.
func disabledInternetNegentropy(reason string) bool {
	switch strings.ToLower(strings.TrimSpace(reason)) {
	case "negentropy disabled", "error: bad msg: negentropy disabled", "blocked: negentropy disabled", "unsupported: negentropy disabled":
		return true
	}
	return false
}

func validReconcileMessage(wire string) bool {
	if len(wire) == 0 || len(wire) > 2*internetReconcileBytes || len(wire)%2 != 0 {
		return false
	}
	decoded, err := hex.DecodeString(wire)
	return err == nil && hex.EncodeToString(decoded) == wire
}

// The SDK emits IDs through its bounded channel. Drain it concurrently with
// each owned round, abort and join on cancellation, and contain parser panics.
func reconcileInternetRound(ctx context.Context, protocol *negentropy.Negentropy, wire string) (string, []nostr.ID, error) {
	if ctx.Err() != nil {
		return "", nil, ctx.Err()
	}
	if !validReconcileMessage(wire) {
		return "", nil, ErrDeliveryPaths
	}
	type result struct {
		next string
		err  error
	}
	finished := make(chan result, 1)
	go func() {
		var value result
		defer func() {
			if recover() != nil {
				value.err = ErrDeliveryPaths
			}
			finished <- value
		}()
		value.next, value.err = protocol.Reconcile(wire)
	}()
	ids := make([]nostr.ID, 0)
	input := protocol.HaveNots
	for {
		select {
		case <-ctx.Done():
			protocol.Abort()
			<-finished
			return "", nil, ctx.Err()
		case id, ok := <-input:
			if !ok {
				input = nil
				continue
			}
			ids = append(ids, id)
		case value := <-finished:
			for {
				select {
				case id, ok := <-input:
					if !ok {
						input = nil
						continue
					}
					ids = append(ids, id)
				default:
					if len(ids) > MaxMessages || value.next != "" && !validReconcileMessage(value.next) {
						return "", nil, ErrBusy
					}
					return value.next, ids, value.err
				}
			}
		}
	}
}

func (a *internetSession) nextHistoryID(prefix string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.historySequence == math.MaxInt64 {
		return "", ErrBusy
	}
	a.historySequence++
	return prefix + strconv.FormatInt(a.historySequence, 10), nil
}

func (a *internetSession) historyWrite(ctx context.Context, envelope nostr.Envelope) error {
	return a.historyExchange(ctx, envelope, 0, nil)
}

// Funding waits use the owned query lifetime, with no database/operation lease.
// The original send and response deadlines begin only once I/O can start.
func (a *internetSession) historyExchange(ctx context.Context, envelope nostr.Envelope, replyBytes int, receive func(context.Context) error) error {
	return a.historyExchangeUntilChange(ctx, envelope, replyBytes, nil, receive)
}

func (a *internetSession) historyExchangeUntilChange(ctx context.Context, envelope nostr.Envelope, replyBytes int, changes <-chan struct{}, receive func(context.Context) error) error {
	wire, err := envelope.MarshalJSON()
	if err != nil {
		return err
	}
	return a.transport.WithTrafficAllowanceUntilChange(ctx, len(wire)+replyBytes, true, changes, func(ctx context.Context) error {
		if err := a.historyWriteWire(ctx, wire); err != nil {
			return err
		}
		if receive != nil {
			return receive(ctx)
		}
		return nil
	})
}

func (a *internetSession) historyWriteWire(ctx context.Context, wire []byte) error {
	op, cancel := internetOperation(ctx)
	defer cancel()
	return a.conn.Write(op, websocket.MessageText, wire)
}

func (a *internetSession) historyRound(ctx context.Context, envelope nostr.Envelope, subscription string) (internetIncoming, error) {
	var item internetIncoming
	err := a.historyExchange(ctx, envelope, 2*internetReconcileBytes+1024, func(ctx context.Context) error {
		var err error
		item, err = a.historyNext(ctx, subscription)
		return err
	})
	return item, err
}

func (a *internetSession) historyNext(ctx context.Context, subscription string) (internetIncoming, error) {
	op, cancel := internetOperation(ctx)
	defer cancel()
	for {
		select {
		case <-op.Done():
			return internetIncoming{}, op.Err()
		case item := <-a.historyIncoming:
			<-a.incomingBudget
			if item.subscription != subscription {
				continue // A retired invocation's response cannot enter this query.
			}
			if item.historyUnavailable {
				a.historyUnsupported.Store(true)
				return internetIncoming{}, errInternetHistoryUnsupported
			}
			if item.historyError {
				return internetIncoming{}, ErrNoPath
			}
			return item, nil
		}
	}
}

// Reconciled reports a successful retained-set snapshot in this Run only. It
// asserts neither retention duration nor future delivery or relay honesty.
func (c *InternetClient) Reconciled() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	a := c.active
	if a == nil || a.ctx.Err() != nil || a.transport == nil || !a.transport.IsCurrent(a.ctx) {
		return false
	}
	a.mu.Lock()
	changes, reconciled := a.phoneChanges, a.reconciled.Load()
	a.mu.Unlock()
	select {
	case <-changes:
		return false // A join invalidates the old recipient-set fact immediately.
	default:
		return reconciled
	}
}

// RetainedSetUnavailable reports an explicit unsupported-capability response in
// this live source invocation. It grants neither retention nor snapshot proof.
func (c *InternetClient) RetainedSetUnavailable() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	a := c.active
	return a != nil && a.ctx.Err() == nil && a.transport.IsCurrent(a.ctx) && a.historyUnsupported.Load()
}

// Reconcile uses the admitted WSS connection and SDK NIP-77, then fetches each
// missing ID through an exact, recipient-bound single-event query. Durable
// source checkpoints advance only in the receive transaction. One query owner
// can run at a time; Run cancels and joins it before returning.
func (c *InternetClient) Reconcile(ctx context.Context) (runErr error) {
	return c.reconcile(ctx, false)
}

func (c *InternetClient) reconcile(ctx context.Context, wait bool) (runErr error) {
	c.mu.Lock()
	a := c.active
	if c.options.History == nil || a == nil || a.ctx.Err() != nil || !a.historyAvailable.Load() {
		c.mu.Unlock()
		return ErrNoPath
	}
	if !wait {
		select {
		case a.historyGate <- struct{}{}:
		default:
			c.mu.Unlock()
			return ErrBusy
		}
	}
	a.requests.Add(1)
	c.mu.Unlock()
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(a.ctx, cancel)
	if wait {
		select {
		case a.historyGate <- struct{}{}:
		case <-ctx.Done():
			stop()
			cancel()
			a.requests.Done()
			return ctx.Err()
		}
	}
	a.mu.Lock()
	epoch := a.deferredEpoch
	a.mu.Unlock()
	defer func() {
		stop()
		cancel()
		a.mu.Lock()
		a.historyID, a.fetchID = "", ""
		a.mu.Unlock()
		for {
			select {
			case <-a.historyIncoming:
				<-a.incomingBudget
			default:
				goto drained
			}
		}
	drained:
		if failure := recover(); failure != nil {
			runErr = ErrUnavailable
		}
		if runErr != nil && !errors.Is(runErr, errInternetDeferred) && !errors.Is(runErr, errInternetHistoryUnsupported) {
			a.cancel(runErr)
		}
		if errors.Is(runErr, errInternetDeferred) {
			a.hasDeferred.Store(true)
		}
		<-a.historyGate
		a.requests.Done()
	}()
	a.reconciled.Store(false)
	items, err := c.options.History.internetRecoverySnapshot(ctx, a.endpoint, a.historyStore)
	if err != nil {
		return err
	}
	data := vector.New()
	deferred := make(map[nostr.ID]uint8)
	for _, item := range items {
		data.Insert(item.CreatedAt, item.ID)
		if item.deferred {
			deferred[item.ID] = item.class
		}
	}
	if len(deferred) > 0 {
		a.hasDeferred.Store(true)
	}
	filter := a.recipientFilter()
	if a.historyUnsupported.Load() {
		// Retry only already-known deferred IDs with the existing exact NIP-01
		// fetches. Never replace a complete retained set with a truncated page or
		// claim reconciliation from EOSE on the live-only subscription.
		if err := c.retryInternetDeferred(ctx, a, deferred, filter); err != nil {
			return err
		}
		a.mu.Lock()
		if a.deferredEpoch != epoch {
			a.mu.Unlock()
			return errInternetDeferred
		}
		a.hasDeferred.Store(false)
		a.mu.Unlock()
		return errInternetHistoryUnsupported
	}
	data.Seal()
	protocol := negentropy.New(data, internetReconcileBytes, false, true)
	defer protocol.Abort()
	id, err := a.nextHistoryID("beacon-neg-")
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.historyID = id
	a.mu.Unlock()
	wire := protocol.Start()
	if !validReconcileMessage(wire) {
		return ErrBusy
	}
	item, err := a.historyRound(ctx, &nip77.OpenEnvelope{SubscriptionID: id, Filter: filter, Message: wire}, id)
	if err != nil {
		return err
	}
	missing := make(map[nostr.ID]struct{})
	complete := false
	for range internetReconcileRounds {
		op, stop := internetOperation(ctx)
		next, ids, err := reconcileInternetRound(op, protocol, item.negMessage)
		stop()
		if err != nil {
			return err
		}
		for _, eventID := range ids {
			if _, exists := missing[eventID]; exists {
				continue
			}
			missing[eventID] = struct{}{}
			if len(missing) > MaxMessages {
				return ErrBusy
			}
			// Checkpoint each bounded batch before asking for another SDK round.
			// Budget loss/disconnect can then resume from durable set progress.
			if err := c.fetchInternetHistory(ctx, a, eventID, filter); err != nil {
				var postponed *internetDeferredError
				if !errors.As(err, &postponed) {
					return err
				}
				deferred[eventID] = postponed.class
			}
		}
		if next == "" {
			complete = true
			break
		}
		item, err = a.historyRound(ctx, &nip77.MessageEnvelope{SubscriptionID: id, Message: next}, id)
		if err != nil {
			return err
		}
	}
	if !complete {
		return ErrBusy
	}
	if err := a.historyWrite(ctx, &nip77.CloseEnvelope{SubscriptionID: id}); err != nil {
		return err
	}
	if err := c.retryInternetDeferred(ctx, a, deferred, filter); err != nil {
		return err
	}
	a.mu.Lock()
	if a.deferredEpoch != epoch {
		a.mu.Unlock()
		return errInternetDeferred
	}
	a.reconciled.Store(true)
	a.hasDeferred.Store(false)
	a.mu.Unlock()
	return nil
}

func (c *InternetClient) fetchInternetHistory(ctx context.Context, a *internetSession, eventID nostr.ID, filter nostr.Filter) error {
	id, err := a.nextHistoryID("beacon-fetch-")
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.fetchID, a.fetchEvent = id, eventID
	a.mu.Unlock()
	filter.IDs, filter.Limit = []nostr.ID{eventID}, 1
	receive := func(ctx context.Context) error {
		received := false
		var postponed error
		for {
			item, err := a.historyNext(ctx, id)
			if err != nil {
				return err
			}
			if item.eose {
				if !received {
					return ErrNoPath
				}
				closeRequest := nostr.CloseEnvelope(id)
				wire, err := closeRequest.MarshalJSON()
				if err != nil {
					return err
				}
				if err := a.historyWriteWire(ctx, wire); err != nil {
					return err
				}
				return postponed
			}
			if len(item.packet) == 0 || received {
				return ErrDeliveryPaths
			}
			op, cancel := internetOperation(ctx)
			err = c.options.History.receiveInternetFor(op, a.endpoint, item.packet, a.historyStore)
			cancel()
			if err != nil && !errors.Is(err, errInternetDeferred) {
				return err
			}
			postponed = err
			received = true
		}
	}
	for {
		op, cancel := internetOperation(ctx)
		changes, err := c.options.History.recoveryChanges(op, a.historyStore)
		if err != nil {
			cancel()
			return err
		}
		known, err := c.options.History.internetCheckpointConsumed(op, a.endpoint, eventID, a.historyStore)
		cancel()
		if err != nil {
			return err
		}
		if known {
			return nil
		}
		err = a.historyExchangeUntilChange(ctx, &nostr.ReqEnvelope{SubscriptionID: id, Filters: []nostr.Filter{filter}}, MaxPayloadBytes+1024, changes, receive)
		if errors.Is(err, internet.ErrAdmission) && ctx.Err() == nil && a.ctx.Err() == nil {
			select {
			case <-changes:
				continue
			default:
			}
		}
		return err
	}
}

func (c *InternetClient) retryInternetDeferred(ctx context.Context, a *internetSession, pending map[nostr.ID]uint8, filter nostr.Filter) error {
	ids := make([]nostr.ID, 0, len(pending))
	for id := range pending {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b nostr.ID) int {
		if pending[a] != pending[b] {
			return int(pending[a]) - int(pending[b])
		}
		return bytes.Compare(a[:], b[:])
	})
	var receipts, terminals int
	loaded := false
	for _, id := range ids {
		if !loaded {
			op, cancel := internetOperation(ctx)
			var err error
			receipts, terminals, err = c.options.History.internetRecoveryAdmissionFor(op, a.historyStore)
			cancel()
			if err != nil {
				return err
			}
			loaded = true
		}
		class := pending[id]
		if class == internetClassMessage && receipts >= MaxQueued || class == internetClassReceipt && terminals >= MaxQueued {
			continue
		}
		if err := c.fetchInternetHistory(ctx, a, id, filter); err != nil {
			if errors.Is(err, errInternetDeferred) {
				continue
			}
			return err
		}
		delete(pending, id)
		loaded = false
	}
	if len(pending) > 0 {
		return errInternetDeferred
	}
	return nil
}

func (c *InternetClient) historyLoop(a *internetSession) {
	defer a.historyWorkers.Done()
	var observed <-chan struct{}
	for {
		select {
		case <-a.phoneChanges:
			if err := c.refreshPhoneRecipients(a); err != nil {
				a.cancel(err)
				return
			}
		default:
		}
		op, cancel := internetOperation(a.ctx)
		changes, err := c.options.History.recoveryChanges(op, a.historyStore)
		cancel()
		if err != nil {
			a.cancel(err)
			return
		}
		changed := observed != nil && observed != changes
		observed = changes
		if changed && a.hasDeferred.Load() && a.historyAvailable.Load() {
			if err := c.reconcile(a.ctx, true); err != nil && !errors.Is(err, ErrBusy) && !errors.Is(err, errInternetHistoryUnsupported) {
				a.cancel(err)
				return
			}
			continue
		}
		select {
		case <-a.ctx.Done():
			return
		case <-a.historyTrigger:
			if err := c.reconcile(a.ctx, true); err != nil && !errors.Is(err, ErrBusy) && !errors.Is(err, errInternetHistoryUnsupported) {
				a.cancel(err)
				return
			}
		case <-changes:
		case <-a.phoneChanges:
		}
	}
}

func parseInternetNeg(wire []byte) (internetIncoming, bool) {
	var parts []json.RawMessage
	if json.Unmarshal(wire, &parts) != nil || len(parts) != 3 {
		return internetIncoming{}, false
	}
	var label, id string
	if json.Unmarshal(parts[0], &label) != nil || json.Unmarshal(parts[1], &id) != nil || len(id) > 64 {
		return internetIncoming{}, false
	}
	item := internetIncoming{subscription: id}
	switch label {
	case "NEG-MSG":
		var message nip77.MessageEnvelope
		if message.FromJSON(string(wire)) != nil || !validReconcileMessage(message.Message) {
			return internetIncoming{}, false
		}
		item.negMessage = message.Message
	case "NEG-ERR":
		var message nip77.ErrorEnvelope
		if message.FromJSON(string(wire)) != nil || len(message.Reason) > 1024 {
			return internetIncoming{}, false
		}
		item.historyUnavailable = disabledInternetNegentropy(message.Reason)
		item.historyError = !item.historyUnavailable
	default:
		return internetIncoming{}, false
	}
	return item, true
}
