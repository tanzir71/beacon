package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip42"
	"github.com/coder/websocket"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/identity"
)

// The fixture owns remote storage; the reader has no packet cache. Production
// uses the guarded WSS opener, which this protocol-only smoke does not replace.
type relayFixture struct {
	t                                       *testing.T
	endpoint                                string
	recipient                               nostr.PubKey
	stored                                  *nostr.Event
	incoming                                [][]byte
	authRequired, challenged, authenticated bool
	events, queries                         int
}

func (r *relayFixture) push(value nostr.Envelope) {
	wire, err := value.MarshalJSON()
	if err != nil {
		r.t.Fatal(err)
	}
	r.incoming = append(r.incoming, wire)
}

func (r *relayFixture) Read(context.Context) (websocket.MessageType, []byte, error) {
	if len(r.incoming) == 0 {
		return websocket.MessageText, nil, io.EOF
	}
	value := r.incoming[0]
	r.incoming = r.incoming[1:]
	return websocket.MessageText, value, nil
}

func (r *relayFixture) Write(_ context.Context, kind websocket.MessageType, wire []byte) error {
	if kind != websocket.MessageText {
		return errors.New("text required")
	}
	envelope, err := nostr.ParseMessage(string(wire))
	if err != nil {
		return err
	}
	switch message := envelope.(type) {
	case *nostr.EventEnvelope:
		r.events++
		if !message.VerifySignature() || message.Kind != nostr.KindGiftWrap {
			return errors.New("invalid published fixture event")
		}
		copy := message.Event
		r.stored = &copy
		r.push(&nostr.OKEnvelope{EventID: message.ID, OK: true})
	case *nostr.ReqEnvelope:
		r.queries++
		if len(message.Filters) != 1 || len(message.Filters[0].IDs) != 1 || len(message.Filters[0].Kinds) != 1 || message.Filters[0].Kinds[0] != nostr.KindGiftWrap || len(message.Filters[0].Tags["p"]) != 1 || message.Filters[0].Tags["p"][0] != r.recipient.Hex() || message.Filters[0].Limit != 1 {
			return errors.New("readback was not exact and recipient bound")
		}
		if r.authRequired && !r.authenticated {
			if r.challenged {
				return errors.New("repeated query before auth")
			}
			r.challenged = true
			r.push(&nostr.ClosedEnvelope{SubscriptionID: message.SubscriptionID, Reason: "auth-required: recipient only"})
			challenge := "fixture-one-owned-challenge"
			r.push(&nostr.AuthEnvelope{Challenge: &challenge})
			return nil
		}
		if r.stored != nil && message.Filters[0].Matches(*r.stored) {
			subscription := message.SubscriptionID
			r.push(&nostr.EventEnvelope{SubscriptionID: &subscription, Event: *r.stored})
		}
		r.push(&nostr.EOSEEnvelope{SubscriptionID: message.SubscriptionID})
	case *nostr.AuthEnvelope:
		pub, err := nip42.ValidateAuthEvent(message.Event, "fixture-one-owned-challenge", r.endpoint)
		if err != nil || pub != r.recipient {
			return errors.New("recipient authentication failed")
		}
		r.authenticated = true
		r.push(&nostr.OKEnvelope{EventID: message.Event.ID, OK: true})
	default:
		return errors.New("unexpected client envelope")
	}
	return nil
}

func TestDisposableSDKPublishAndIndependentAuthenticatedReadbackSmoke(t *testing.T) {
	ctx := context.Background()
	sender, err := identity.FromSecret(nostr.Generate())
	if err != nil {
		t.Fatal(err)
	}
	recipient, err := identity.FromSecret(nostr.Generate())
	if err != nil {
		t.Fatal(err)
	}
	endpoint := "wss://retention.invalid/"
	state, packets, err := createSamples(ctx, sender, recipient, []string{endpoint})
	if err != nil {
		t.Fatal(err)
	}
	item := state.Samples[0]
	writer := &relayFixture{t: t, endpoint: endpoint, recipient: recipient.NostrPublicKey()}
	accepted, err := exchange(ctx, writer, sender, endpoint, &packets[0], item.EventID, nil)
	if err != nil || !accepted || writer.events != 1 {
		t.Fatalf("publish: %v %v events=%d", accepted, err, writer.events)
	}
	reader := &relayFixture{t: t, endpoint: endpoint, recipient: recipient.NostrPublicKey(), stored: writer.stored, authRequired: true}
	verify := func(ctx context.Context, event nostr.Event) error {
		return verifyReadback(ctx, recipient, state.Sender, item, event)
	}
	readback, err := exchange(ctx, reader, recipient, endpoint, nil, item.EventID, verify)
	if err != nil || !readback || !reader.authenticated || reader.queries != 2 || reader.events != 0 {
		t.Fatalf("readback: %v %v reader=%+v", readback, err, reader)
	}
	// EOSE on a different, empty connection is negative evidence, never success.
	empty := &relayFixture{t: t, endpoint: endpoint, recipient: recipient.NostrPublicKey()}
	if verified, err := exchange(ctx, empty, recipient, endpoint, nil, item.EventID, verify); err != nil || verified {
		t.Fatalf("empty readback: %v %v", verified, err)
	}
	// A valid outer signature is insufficient if the decrypted expected body is
	// different. A damaged signature and a different recipient also fail closed.
	wrong := item
	wrong.BodySHA256 = strings.Repeat("0", 64)
	if verifyReadback(ctx, recipient, state.Sender, wrong, packets[0]) == nil {
		t.Fatal("accepted different decrypted body")
	}
	corrupt := packets[0]
	corrupt.Sig[0] ^= 1
	if verify(ctx, corrupt) == nil {
		t.Fatal("accepted corrupt signature")
	}
	if verifyReadback(ctx, sender, state.Sender, item, packets[0]) == nil {
		t.Fatal("accepted other recipient")
	}
}

func TestResearchCandidateAndFreshStateBoundariesSmoke(t *testing.T) {
	for _, input := range []string{
		`{"version":1,"candidates":[]}`,
		`{"version":1,"candidates":["ws://relay.invalid/"]}`,
		`{"version":1,"candidates":["wss://relay.invalid/?secret=x"]}`,
		`{"version":1,"candidates":["wss://relay.invalid/","wss://relay.invalid/"]}`,
		`{"version":1,"candidates":["wss://relay.invalid/"],"unexpected":true}`,
		`{"version":1,"candidates":["wss://relay.invalid/"]} {}`,
	} {
		if _, err := candidateURLs(strings.NewReader(input)); err == nil {
			t.Fatalf("accepted %s", input)
		}
	}
	if err := run(context.Background(), []string{"-mode", "recheck", "-state", t.TempDir(), "-candidates", "unused"}, io.Discard, io.Discard); err == nil {
		t.Fatal("recheck accepted fresh candidate grants")
	}
	if err := run(context.Background(), []string{"-mode", "recheck", "-state", t.TempDir()}, io.Discard, io.Discard); err == nil {
		t.Fatal("recheck manufactured missing research state")
	}
	directory := t.TempDir()
	candidates := filepath.Join(directory, "candidates.json")
	if err := os.WriteFile(candidates, []byte(`{"version":1,"candidates":["wss://relay.invalid/"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), []string{"-mode", "publish", "-state", directory, "-candidates", candidates}, io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "fresh research directory") {
		t.Fatalf("publish reused an existing directory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(directory, "sender.key")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("refused publication created an identity")
	}
	if err := run(context.Background(), []string{"-mode", "recover", "-state", directory, "-candidates", candidates}, io.Discard, io.Discard); err == nil {
		t.Fatal("recovery accepted fresh source grants")
	}
	if err := run(context.Background(), []string{"-mode", "publish", "-state", directory, "-candidates", candidates, "-endpoint", "wss://existing.invalid"}, io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "use -mode") {
		t.Fatal("publication accepted a revisit selector", err)
	}
}

func TestResearchEndpointSelectorCannotAddASource(t *testing.T) {
	directory := t.TempDir()
	sender, err := identity.Open(filepath.Join(directory, "sender.key"))
	if err != nil {
		t.Fatal(err)
	}
	recipient, err := identity.Open(filepath.Join(directory, "recipient.key"))
	if err != nil {
		t.Fatal(err)
	}
	value, _, err := createSamples(t.Context(), sender, recipient, []string{"wss://existing.invalid"})
	if err != nil {
		t.Fatal(err)
	}
	if err := save(directory, value); err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct{ target, reason string }{{"wss://new.invalid", "not present"}, {"wss://existing.invalid", "no accepted research event"}} {
		err := run(t.Context(), []string{"-mode", "recheck", "-state", directory, "-endpoint", check.target}, io.Discard, io.Discard)
		if err == nil || !strings.Contains(err.Error(), check.reason) {
			t.Fatal("invalid selector reached source owners", check.target, err)
		}
	}
	if _, err := os.Stat(filepath.Join(directory, "sources-0.db")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("invalid selector created source grants", err)
	}
}

func TestRecoveryRequiresExpectedEncryptedMessageAndExactSourceInventorySmoke(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	sender, err := identity.FromSecret(nostr.Generate())
	if err != nil {
		t.Fatal(err)
	}
	recipient, err := identity.FromSecret(nostr.Generate())
	if err != nil {
		t.Fatal(err)
	}
	state, packets, err := createSamples(ctx, sender, recipient, []string{"wss://retention.invalid"})
	if err != nil {
		t.Fatal(err)
	}
	service := events.NewService(events.Options{Identity: recipient, DatabasePath: filepath.Join(t.TempDir(), "messages.db")})
	storeContext, stop := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- service.Run(storeContext) }()
	defer func() {
		stop()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	for !service.Ready() {
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(time.Millisecond):
		}
	}
	item := state.Samples[0]
	if verified, err := verifyRecoveredStore(ctx, service, recipient, state.Sender, item); err != nil || verified {
		t.Fatalf("empty local store counted as readback: %v %v", verified, err)
	}
	wire, err := json.Marshal(packets[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ReceiveInternet(ctx, item.Endpoint, wire); err != nil {
		t.Fatal(err)
	}
	if verified, err := verifyRecoveredStore(ctx, service, recipient, state.Sender, item); err != nil || !verified {
		t.Fatalf("committed encrypted source message not verified: %v %v", verified, err)
	}
	otherSource := item
	otherSource.Endpoint = "wss://other.invalid"
	if verified, err := verifyRecoveredStore(ctx, service, recipient, state.Sender, otherSource); err != nil || verified {
		t.Fatalf("different source counted as readback: %v %v", verified, err)
	}
	wrongBody := item
	wrongBody.BodySHA256 = strings.Repeat("0", 64)
	if verified, err := verifyRecoveredStore(ctx, service, recipient, state.Sender, wrongBody); err == nil || verified {
		t.Fatalf("different body counted as recovery: %v %v", verified, err)
	}
}
