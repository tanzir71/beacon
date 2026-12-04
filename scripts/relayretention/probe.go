package main

import (
	"context"
	"errors"
	"strings"
	"time"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip42"
	"github.com/coder/websocket"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/internet"
	"github.com/tanzir71/beacon/internal/links/policy"
)

const subscription = "s7-exact-readback"

type socket interface {
	Read(context.Context) (websocket.MessageType, []byte, error)
	Write(context.Context, websocket.MessageType, []byte) error
}

func observe(parent context.Context, transport *internet.Transport, route addressbook.InternetSeedRoute, id *identity.Identity, publish *nostr.Event, eventID string, verify func(context.Context, nostr.Event) error) (bool, error) {
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	client, err := transport.Client(ctx, route)
	if err != nil {
		return false, err
	}
	defer func() { _ = client.Close() }()
	stop := context.AfterFunc(client.Context(), cancel)
	defer stop()
	handshake, stopHandshake := context.WithTimeout(ctx, time.Duration(policy.Internet().AttemptMillis)*time.Millisecond)
	conn, response, err := websocket.Dial(handshake, route.URL, &websocket.DialOptions{HTTPClient: client.HTTP(), CompressionMode: websocket.CompressionDisabled})
	stopHandshake()
	if response != nil && response.Body != nil {
		_ = response.Body.Close()
	}
	if err != nil {
		return false, err
	}
	defer func() { _ = conn.CloseNow() }()
	// The probe's own generated message is small; arbitrary relay frames cannot
	// turn the exact lookup into a bulk transfer or an unbounded subscription.
	conn.SetReadLimit(16 << 10)
	if err := client.HandshakeSucceeded(ctx); err != nil {
		return false, err
	}
	var verified bool
	err = client.WithTrafficAllowance(ctx, 8<<10, true, func(operation context.Context) error {
		var err error
		verified, err = exchange(operation, conn, id, route.URL, publish, eventID, verify)
		return err
	})
	if err == nil && !client.IsCurrent(ctx) {
		return false, errors.New("research source changed before observation completed")
	}
	return verified, err
}

func exchange(ctx context.Context, conn socket, id *identity.Identity, endpoint string, publish *nostr.Event, eventID string, verify func(context.Context, nostr.Event) error) (bool, error) {
	expectedID, err := nostr.IDFromHex(eventID)
	if err != nil {
		return false, err
	}
	var request nostr.Envelope = &nostr.ReqEnvelope{SubscriptionID: subscription, Filters: []nostr.Filter{{IDs: []nostr.ID{expectedID}, Kinds: []nostr.Kind{nostr.KindGiftWrap}, Tags: nostr.TagMap{"p": []string{id.NostrPublicKey().Hex()}}, Limit: 1}}}
	if publish != nil {
		if publish.ID != expectedID || publish.ID != publish.GetID() || !publish.VerifySignature() || publish.Kind != nostr.KindGiftWrap {
			return false, errors.New("invalid research publication")
		}
		request = &nostr.EventEnvelope{Event: *publish}
	} else if verify == nil {
		return false, errors.New("readback requires authenticated decryption")
	}
	write := func(envelope nostr.Envelope) error {
		wire, err := envelope.MarshalJSON()
		if err != nil {
			return err
		}
		return conn.Write(ctx, websocket.MessageText, wire)
	}
	if err := write(request); err != nil {
		return false, err
	}
	var authID nostr.ID
	authPending, authed := false, false
	total := 0
	for frame := 0; frame < 64; frame++ {
		kind, wire, err := conn.Read(ctx)
		if err != nil {
			return false, err
		}
		total += len(wire)
		if kind != websocket.MessageText || total > 32<<10 {
			return false, errors.New("research response exceeds its text/frame bound")
		}
		envelope, err := nostr.ParseMessage(string(wire))
		if err != nil {
			return false, errors.New("invalid relay protocol response")
		}
		switch message := envelope.(type) {
		case *nostr.AuthEnvelope:
			if message.Challenge == nil || len(*message.Challenge) == 0 || len(*message.Challenge) > 1024 || authPending || authed {
				return false, errors.New("unexpected or repeated authentication challenge")
			}
			auth := nip42.CreateUnsignedAuthEvent(*message.Challenge, id.NostrPublicKey(), endpoint)
			if err := id.Signer().SignEvent(ctx, &auth); err != nil {
				return false, err
			}
			authID, authPending = auth.ID, true
			if err := write(&nostr.AuthEnvelope{Event: auth}); err != nil {
				return false, err
			}
		case *nostr.OKEnvelope:
			if authPending && message.EventID == authID {
				if !message.OK {
					return false, errors.New("relay rejected disposable identity authentication")
				}
				authPending, authed = false, true
				// Retry only the identical event/query after authentication. No new
				// event, key, connection, source approval or retry ledger is created.
				if err := write(request); err != nil {
					return false, err
				}
			} else if publish != nil && message.EventID == expectedID {
				if message.OK {
					return true, nil
				}
				if strings.HasPrefix(message.Reason, "auth-required:") && !authed {
					continue
				}
				return false, errors.New("relay rejected gift wrap: " + message.Reason)
			}
		case *nostr.EventEnvelope:
			if publish != nil || message.SubscriptionID == nil || *message.SubscriptionID != subscription {
				return false, errors.New("unsolicited event outside exact readback")
			}
			if err := verify(ctx, message.Event); err != nil {
				return false, err
			}
			return true, nil
		case *nostr.EOSEEnvelope:
			if publish == nil && message.SubscriptionID == subscription && !authPending {
				return false, nil
			}
		case *nostr.ClosedEnvelope:
			if publish == nil && message.SubscriptionID == subscription {
				if strings.HasPrefix(message.Reason, "auth-required:") && !authed {
					continue
				}
				return false, errors.New("relay closed exact readback: " + message.Reason)
			}
		case *nostr.NoticeEnvelope:
			// Notices are informational, never evidence of storage or delivery.
		default:
			return false, errors.New("unexpected relay protocol response")
		}
	}
	return false, errors.New("research response frame bound reached")
}
