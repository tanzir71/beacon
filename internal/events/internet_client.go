package events

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip42"
	"github.com/coder/websocket"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/links/policy"
)

const internetSubscription = "beacon-private"

// InternetClientOptions binds one WSS reader to an admitted transport and the
// Events receive boundary. Receive must honor ctx and commit before returning.
// KeepaliveAllowed reflects the owner's idle/battery state, never server input.
// History selects committed source-set recovery and owns receiving; Receive is
// used only when History is nil. History must use the same installation identity.
type InternetClientOptions struct {
	Identity         *identity.Identity
	Transport        *internet.Transport
	Receive          func(context.Context, []byte) error
	KeepaliveAllowed func() bool
	History          *Service
}

// InternetClient owns one source connection per Run. New performs no I/O.
// The source/policy owner must cancel Run when delivery mode changes. This is
// not a scheduler, retention proof, mailbox or qualified receipt completion.
type InternetClient struct {
	options InternetClientOptions
	runMu   sync.Mutex
	mu      sync.Mutex
	active  *internetSession
}

type internetIncoming struct {
	packet             []byte
	challenge          string
	authClosed         bool
	eose               bool
	subscription       string
	negMessage         string
	historyError       bool
	historyUnavailable bool
}
type internetPending struct {
	id     nostr.ID
	answer chan bool
}
type internetSession struct {
	ctx                context.Context
	cancel             context.CancelCauseFunc
	conn               *websocket.Conn
	incoming           chan internetIncoming
	done               chan struct{}
	requests           sync.WaitGroup
	publish            chan struct{}
	ready              atomic.Bool
	answeredAt         atomic.Int64 // Actual matching protocol response, never a local status read.
	authSeen           atomic.Bool
	mu                 sync.Mutex
	pending            map[*internetPending]struct{}
	endpoint           string
	incomingBudget     chan struct{}
	historyIncoming    chan internetIncoming
	historyGate        chan struct{}
	historyTrigger     chan struct{}
	historyWorkers     sync.WaitGroup
	historyAvailable   atomic.Bool
	historyUnsupported atomic.Bool
	reconciled         atomic.Bool
	historySequence    int64
	historyID          string
	fetchID            string
	fetchEvent         nostr.ID
	hasDeferred        atomic.Bool
	deferredEpoch      uint64 // protected by mu; live deferral invalidates an older snapshot.
	historyStore       *invocation
	transport          *internet.Client
	acceptedOriginals  map[nostr.ID]time.Time // same-source/Run positive OK pacing; protected by mu
	recipients         []string               // Authenticated held keys; protected by mu.
	phoneChanges       <-chan struct{}        // Owned by the single history worker.
}

// NewInternetClient allocates configuration only; Run owns all native resources.
func NewInternetClient(options InternetClientOptions) *InternetClient {
	return &InternetClient{options: options}
}

// Ready identifies a connected reader whose exact private subscription was sent.
// It is not a retention promise or recipient acknowledgement.
func (c *InternetClient) Ready() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.active != nil && c.active.ctx.Err() == nil && c.active.ready.Load()
}

func internetOperation(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, time.Duration(policy.Internet().OperationMillis)*time.Millisecond)
}

// Run connects through the exact signed source and joins its sole reader and
// bounded publishers before returning. It cannot overlap a retiring invocation.
func (c *InternetClient) Run(ctx context.Context, route addressbook.InternetSeedRoute) (runErr error) {
	if !c.runMu.TryLock() {
		return ErrBusy
	}
	defer c.runMu.Unlock()
	if ctx.Err() != nil {
		return nil
	}
	if c.options.Identity == nil || c.options.Identity.Signer() == nil || c.options.Transport == nil || c.options.Receive == nil && c.options.History == nil || c.options.KeepaliveAllowed == nil {
		return ErrUnavailable
	}
	if c.options.History != nil && (c.options.History.options.Identity == nil || c.options.History.options.Identity.NostrPublicKey() != c.options.Identity.NostrPublicKey()) {
		return ErrUnavailable
	}
	var historyStore *invocation
	if c.options.History != nil {
		var release func()
		var err error
		historyStore, _, release, err = c.options.History.acquire(ctx)
		if err != nil {
			return err
		}
		release()
		parent, cancelParent := context.WithCancel(ctx)
		stop := context.AfterFunc(historyStore.ctx, cancelParent)
		defer func() { stop(); cancelParent() }()
		ctx = parent
	}
	client, err := c.options.Transport.Client(ctx, route)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	connectionCtx, cancel := context.WithCancelCause(client.Context())
	defer cancel(context.Canceled)
	handshake, cancelHandshake := context.WithTimeout(connectionCtx, time.Duration(policy.Internet().AttemptMillis)*time.Millisecond)
	conn, response, err := websocket.Dial(handshake, route.URL, &websocket.DialOptions{HTTPClient: client.HTTP(), CompressionMode: websocket.CompressionDisabled})
	cancelHandshake()
	if response != nil && response.Body != nil {
		_ = response.Body.Close()
	}
	if err != nil {
		return err
	}
	defer func() { _ = conn.CloseNow() }()
	conn.SetReadLimit(policy.Internet().WSMessageBytes)
	op, cancelOp := internetOperation(connectionCtx)
	err = client.HandshakeSucceeded(op)
	cancelOp()
	if err != nil {
		return err
	}
	a := &internetSession{ctx: connectionCtx, cancel: cancel, conn: conn, incoming: make(chan internetIncoming, policy.Internet().WSIncoming), done: make(chan struct{}), publish: make(chan struct{}, policy.Internet().WSUserPublications), pending: make(map[*internetPending]struct{})}
	a.endpoint = route.URL
	a.transport = client
	a.historyStore = historyStore
	a.incomingBudget = make(chan struct{}, policy.Internet().WSIncoming)
	a.historyIncoming = make(chan internetIncoming, policy.Internet().WSIncoming)
	a.historyGate, a.historyTrigger = make(chan struct{}, 1), make(chan struct{}, 1)
	a.recipients = []string{c.options.Identity.NostrPublicKey().Hex()}
	if c.options.History != nil {
		op, cancel := internetOperation(a.ctx)
		a.recipients, a.phoneChanges, err = c.options.History.internetRecipients(op, historyStore)
		cancel()
		if err != nil {
			return err
		}
	}
	go c.readInternet(a)
	defer func() {
		c.mu.Lock()
		c.active = nil
		cancel(context.Canceled)
		c.mu.Unlock()
		_ = conn.CloseNow()
		<-a.done
		a.historyWorkers.Wait()
		a.requests.Wait()
		if failure := recover(); failure != nil {
			runErr = ErrUnavailable
		}
	}()
	subscribe := func() error {
		request := c.subscription(a)
		wire, err := request.MarshalJSON()
		if err != nil {
			return err
		}
		op, cancel := internetOperation(a.ctx)
		defer cancel()
		return a.conn.Write(op, websocket.MessageText, wire)
	}
	if err := subscribe(); err != nil {
		return err
	}
	a.ready.Store(true)
	c.mu.Lock()
	c.active = a
	c.mu.Unlock()
	if c.options.History != nil {
		a.historyWorkers.Add(1)
		go c.historyLoop(a)
	}
	timer := time.NewTimer(policy.InternetKeepaliveDelay())
	defer timer.Stop()
	var authTimer *time.Timer
	var authTimeout <-chan time.Time
	defer func() {
		if authTimer != nil {
			authTimer.Stop()
		}
	}()
	authenticated, toleratedAuthClose := false, false
	for {
		select {
		case <-a.ctx.Done():
			if ctx.Err() != nil || client.Context().Err() != nil {
				return nil
			}
			return context.Cause(a.ctx)
		case <-timer.C:
			if c.options.KeepaliveAllowed() {
				op, cancel := internetOperation(a.ctx)
				err := a.transport.WithTrafficAllowance(op, 256, false, func(ctx context.Context) error { return a.conn.Ping(ctx) })
				cancel()
				if err != nil && !errors.Is(err, internet.ErrAdmission) {
					return err
				}
				if err == nil {
					a.noteReachAnswer()
				}
				if c.options.History != nil && a.historyAvailable.Load() {
					select {
					case a.historyTrigger <- struct{}{}:
					default:
					}
				}
			}
			timer.Reset(policy.InternetKeepaliveDelay())
		case <-authTimeout:
			return ErrNoPath
		case item := <-a.incoming:
			<-a.incomingBudget
			if item.challenge != "" {
				event := nip42.CreateUnsignedAuthEvent(item.challenge, c.options.Identity.NostrPublicKey(), route.URL)
				op, cancel := internetOperation(a.ctx)
				err := c.options.Identity.Signer().SignEvent(op, &event)
				if err == nil {
					_, err = a.offer(op, event.ID, &nostr.AuthEnvelope{Event: event})
				}
				cancel()
				if err != nil {
					return err
				}
				authenticated = true
				if authTimer != nil {
					authTimer.Stop()
					authTimeout = nil
				}
				if err := subscribe(); err != nil {
					return err
				}
				a.ready.Store(true)
			} else if item.authClosed {
				if toleratedAuthClose {
					return ErrNoPath
				}
				toleratedAuthClose = true
				if authenticated {
					a.ready.Store(true)
					continue
				}
				authTimer = time.NewTimer(time.Duration(policy.Internet().OperationMillis) * time.Millisecond)
				authTimeout = authTimer.C
			} else if len(item.packet) != 0 {
				op, cancel := internetOperation(a.ctx)
				var err error
				if c.options.History != nil {
					err = c.options.History.receiveInternetFor(op, a.endpoint, item.packet, a.historyStore)
				} else {
					err = c.options.Receive(op, item.packet)
				}
				cancel()
				if err != nil && (c.options.History == nil || !errors.Is(err, errInternetDeferred)) {
					if ctx.Err() != nil || client.Context().Err() != nil {
						return nil
					}
					return err
				}
				if errors.Is(err, errInternetDeferred) {
					a.mu.Lock()
					a.deferredEpoch++
					a.hasDeferred.Store(true)
					a.reconciled.Store(false)
					a.mu.Unlock()
				}
				if a.hasDeferred.Load() && a.historyAvailable.Load() {
					select {
					case a.historyTrigger <- struct{}{}:
					default:
					}
				}
			} else if item.eose && c.options.History != nil && a.historyAvailable.CompareAndSwap(false, true) {
				select {
				case a.historyTrigger <- struct{}{}:
				default:
				}
			}
		}
	}
}

func (c *InternetClient) readInternet(a *internetSession) {
	defer close(a.done)
	defer func() {
		if recover() != nil {
			a.cancel(ErrUnavailable)
		}
	}()
	for {
		wire, err := a.readMessage()
		if err != nil {
			a.cancel(err)
			return
		}
		if !utf8.Valid(wire) || !json.Valid(wire) {
			a.cancel(ErrDeliveryPaths)
			return
		}
		envelope, err := nostr.ParseMessage(string(wire))
		if err != nil {
			if item, ok := parseInternetNeg(wire); ok && c.options.History != nil {
				if !a.queueInternet(item, true) {
					return
				}
				continue
			}
			a.cancel(ErrDeliveryPaths)
			return
		}
		var item internetIncoming
		historical := false
		switch message := envelope.(type) {
		case *nostr.OKEnvelope:
			a.mu.Lock()
			for pending := range a.pending {
				if pending.id == message.EventID {
					if message.OK {
						a.noteReachAnswer()
					}
					select {
					case pending.answer <- message.OK:
					default:
					}
					break
				}
			}
			a.mu.Unlock()
			continue
		case *nostr.EventEnvelope:
			if message.SubscriptionID == nil {
				continue
			}
			item.subscription = *message.SubscriptionID
			a.mu.Lock()
			fetchID, fetchEvent := a.fetchID, a.fetchEvent
			a.mu.Unlock()
			historical = item.subscription == fetchID && fetchID != ""
			if item.subscription != internetSubscription && !historical {
				continue
			}
			if message.Kind != 1059 || !a.acceptsRecipient(message.Tags) || message.ID != message.GetID() || !message.VerifySignature() || historical && message.ID != fetchEvent {
				if historical {
					a.cancel(ErrDeliveryPaths)
					return
				}
				continue
			}
			packet, err := message.Event.MarshalJSON()
			if err != nil || len(packet) > MaxPayloadBytes {
				a.cancel(ErrDeliveryPaths)
				return
			}
			item.packet = packet
			a.noteReachAnswer()
		case *nostr.AuthEnvelope:
			if message.Challenge == nil || *message.Challenge == "" || len(*message.Challenge) > policy.Internet().WSChallengeBytes || !a.authSeen.CompareAndSwap(false, true) {
				a.cancel(ErrDeliveryPaths)
				return
			}
			item.challenge = *message.Challenge
		case *nostr.ClosedEnvelope:
			a.mu.Lock()
			fetchID := a.fetchID
			a.mu.Unlock()
			if message.SubscriptionID == fetchID && fetchID != "" {
				item.subscription, item.historyError, historical = fetchID, true, true
				break
			}
			if message.SubscriptionID != internetSubscription {
				continue
			}
			if !strings.HasPrefix(message.Reason, "auth-required:") {
				a.cancel(ErrNoPath)
				return
			}
			a.ready.Store(false)
			a.answeredAt.Store(0)
			item.authClosed = true
		case *nostr.EOSEEnvelope:
			a.mu.Lock()
			fetchID := a.fetchID
			a.mu.Unlock()
			historical = message.SubscriptionID == fetchID && fetchID != ""
			if message.SubscriptionID != internetSubscription && !historical {
				continue
			}
			item.subscription, item.eose = message.SubscriptionID, true
			a.noteReachAnswer()
		case *nostr.NoticeEnvelope:
			if !disabledInternetNegentropy(string(*message)) || c.options.History == nil {
				continue
			}
			a.mu.Lock()
			id := a.historyID
			a.mu.Unlock()
			if id == "" {
				continue
			}
			item.subscription, item.historyUnavailable, historical = id, true, true
		default:
			a.cancel(ErrDeliveryPaths)
			return
		}
		if !a.queueInternet(item, historical) {
			return
		}
	}
}

// Both consumers share the original eight-item queue allowance. The history
// channel does not create an additional payload backlog.
func (a *internetSession) queueInternet(item internetIncoming, historical bool) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if historical && (item.subscription == "" || item.subscription != a.historyID && item.subscription != a.fetchID) {
		return true
	}
	select {
	case a.incomingBudget <- struct{}{}:
	default:
		a.cancel(ErrBusy)
		return false
	}
	queue := a.incoming
	if historical {
		queue = a.historyIncoming
	}
	select {
	case queue <- item:
		return true
	default:
		<-a.incomingBudget
		a.cancel(ErrBusy)
		return false
	}
}

// Idle reads may wait for the next header under the source lifetime. Once a
// data message starts, its entire body must finish within the existing operation
// bound. A large/unfinished frame cannot hide in a traffic-allowance wait. The
// WebSocket library still owns framing, control handling and the 64 KiB ceiling.
func (a *internetSession) readMessage() ([]byte, error) {
	ctx, cancel := context.WithCancel(a.ctx)
	defer cancel()
	kind, reader, err := a.conn.Reader(ctx)
	if err != nil {
		return nil, err
	}
	if kind != websocket.MessageText {
		return nil, ErrDeliveryPaths
	}
	finished := make(chan struct{})
	timer := time.AfterFunc(time.Duration(policy.Internet().OperationMillis)*time.Millisecond, func() {
		cancel()
		close(finished)
	})
	defer func() {
		if !timer.Stop() {
			<-finished
		}
	}()
	return io.ReadAll(reader)
}

func (a *internetSession) offer(ctx context.Context, id nostr.ID, envelope nostr.Envelope) (bool, error) {
	request := &internetPending{id: id, answer: make(chan bool, 1)}
	a.mu.Lock()
	if len(a.pending) >= policy.Internet().WSPending {
		a.mu.Unlock()
		return false, ErrBusy
	}
	a.pending[request] = struct{}{}
	a.mu.Unlock()
	defer func() { a.mu.Lock(); delete(a.pending, request); a.mu.Unlock() }()
	wire, err := envelope.MarshalJSON()
	if err != nil || int64(len(wire)) > policy.Internet().WSMessageBytes {
		return false, ErrDeliveryPaths
	}
	accepted := false
	err = a.transport.WithTrafficAllowance(ctx, len(wire)+512, true, func(ctx context.Context) error {
		if err := a.conn.Write(ctx, websocket.MessageText, wire); err != nil {
			return err
		}
		select {
		case value := <-request.answer:
			if !value {
				return ErrDeliveryPaths
			}
			accepted = true
			return nil
		case <-ctx.Done():
			return ctx.Err()
		case <-a.ctx.Done():
			return ErrNoPath
		}
	})
	if errors.Is(err, internet.ErrAdmission) {
		err = ErrNoPath
	}
	return accepted, err
}

// Publish reports only the exact source's matching OK. Automatic originals may
// reuse that acknowledgement within this Run's traffic window; controls always
// send afresh. It NEVER asserts device arrival or remote retention.
// One user publication is admitted at a time, alongside one bounded auth control.
func (c *InternetClient) Publish(ctx context.Context, recipient string, packet []byte) (DeliveryResult, error) {
	if err := ctx.Err(); err != nil {
		return DeliveryResult{}, err
	}
	pub, err := nostr.PubKeyFromHex(recipient)
	var event nostr.Event
	if err != nil || recipient != pub.Hex() || len(packet) == 0 || len(packet) > MaxPayloadBytes || json.Unmarshal(packet, &event) != nil || event.Kind != 1059 || !hasRecipient(event.Tags, pub) || event.ID != event.GetID() || !event.VerifySignature() {
		return DeliveryResult{}, ErrDeliveryPaths
	}
	c.mu.Lock()
	a := c.active
	if a == nil || a.ctx.Err() != nil || !a.ready.Load() {
		c.mu.Unlock()
		return DeliveryResult{}, ErrNoPath
	}
	select {
	case a.publish <- struct{}{}:
	default:
		c.mu.Unlock()
		return DeliveryResult{}, ErrBusy
	}
	a.requests.Add(1)
	c.mu.Unlock()
	defer func() { <-a.publish; a.requests.Done() }()
	ctx, cancel := internetOperation(ctx)
	stop := context.AfterFunc(a.ctx, cancel)
	defer func() { stop(); cancel() }()
	if !a.transport.IsCurrent(ctx) {
		return DeliveryResult{}, ErrNoPath
	}
	original, _ := ctx.Value(internetOriginalOfferKey{}).(bool)
	if original && a.recentOriginalAcceptance(event.ID, time.Now()) {
		return DeliveryResult{Accepted: true}, nil
	}
	accepted, err := a.offer(ctx, event.ID, &nostr.EventEnvelope{Event: event})
	if original && accepted && err == nil {
		a.rememberOriginalAcceptance(event.ID, time.Now())
	}
	return DeliveryResult{Accepted: accepted}, err
}
