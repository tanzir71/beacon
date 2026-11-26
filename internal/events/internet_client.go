package events

import (
	"context"
	"encoding/json"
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
type InternetClientOptions struct {
	Identity         *identity.Identity
	Transport        *internet.Transport
	Receive          func(context.Context, []byte) error
	KeepaliveAllowed func() bool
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
	packet     []byte
	challenge  string
	authClosed bool
	eose       bool
}
type internetPending struct {
	id     nostr.ID
	answer chan bool
}
type internetSession struct {
	ctx      context.Context
	cancel   context.CancelCauseFunc
	conn     *websocket.Conn
	incoming chan internetIncoming
	done     chan struct{}
	requests sync.WaitGroup
	publish  chan struct{}
	ready    atomic.Bool
	authSeen atomic.Bool
	mu       sync.Mutex
	pending  map[*internetPending]struct{}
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
	if c.options.Identity == nil || c.options.Identity.Signer() == nil || c.options.Transport == nil || c.options.Receive == nil || c.options.KeepaliveAllowed == nil {
		return ErrUnavailable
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
	go c.readInternet(a)
	defer func() {
		c.mu.Lock()
		c.active = nil
		cancel(context.Canceled)
		c.mu.Unlock()
		_ = conn.CloseNow()
		<-a.done
		a.requests.Wait()
		if failure := recover(); failure != nil {
			runErr = ErrUnavailable
		}
	}()
	subscribe := func() error {
		request := nostr.ReqEnvelope{SubscriptionID: internetSubscription, Filters: []nostr.Filter{{Kinds: []nostr.Kind{1059}, Tags: nostr.TagMap{"p": []string{c.options.Identity.NostrPublicKey().Hex()}}, Limit: QueryLimit}}}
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
				err := a.conn.Ping(op)
				cancel()
				if err != nil {
					return err
				}
			}
			timer.Reset(policy.InternetKeepaliveDelay())
		case <-authTimeout:
			return ErrNoPath
		case item := <-a.incoming:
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
				err := c.options.Receive(op, item.packet)
				cancel()
				if err != nil {
					return err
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
			a.cancel(ErrDeliveryPaths)
			return
		}
		var item internetIncoming
		switch message := envelope.(type) {
		case *nostr.OKEnvelope:
			a.mu.Lock()
			for pending := range a.pending {
				if pending.id == message.EventID {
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
			if message.SubscriptionID == nil || *message.SubscriptionID != internetSubscription || message.Kind != 1059 || !hasRecipient(message.Tags, c.options.Identity.NostrPublicKey()) || message.ID != message.GetID() || !message.VerifySignature() {
				continue
			}
			packet, err := message.Event.MarshalJSON()
			if err != nil || len(packet) > MaxPayloadBytes {
				a.cancel(ErrDeliveryPaths)
				return
			}
			item.packet = packet
		case *nostr.AuthEnvelope:
			if message.Challenge == nil || *message.Challenge == "" || len(*message.Challenge) > policy.Internet().WSChallengeBytes || !a.authSeen.CompareAndSwap(false, true) {
				a.cancel(ErrDeliveryPaths)
				return
			}
			item.challenge = *message.Challenge
		case *nostr.ClosedEnvelope:
			if message.SubscriptionID != internetSubscription {
				continue
			}
			if !strings.HasPrefix(message.Reason, "auth-required:") {
				a.cancel(ErrNoPath)
				return
			}
			a.ready.Store(false)
			item.authClosed = true
		case *nostr.EOSEEnvelope:
			if message.SubscriptionID != internetSubscription {
				continue
			}
			item.eose = true
		case *nostr.NoticeEnvelope:
			continue
		default:
			a.cancel(ErrDeliveryPaths)
			return
		}
		select {
		case a.incoming <- item:
		default:
			a.cancel(ErrBusy)
			return
		}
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
	if err := a.conn.Write(ctx, websocket.MessageText, wire); err != nil {
		return false, err
	}
	select {
	case accepted := <-request.answer:
		if !accepted {
			return false, ErrDeliveryPaths
		}
		return true, nil
	case <-ctx.Done():
		return false, ctx.Err()
	case <-a.ctx.Done():
		return false, ErrNoPath
	}
}

// Publish reports only the relay's matching OK. It NEVER asserts device arrival.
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
	accepted, err := a.offer(ctx, event.ID, &nostr.EventEnvelope{Event: event})
	return DeliveryResult{Accepted: accepted}, err
}
