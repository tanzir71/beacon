package events

import (
	"bytes"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip17"
)

func TestInternetPressurePersistsDiscoveryWithoutClaimingConsumption(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	sender := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "a.db")})
	start(t, sender)
	database := filepath.Join(t.TempDir(), "b.db")
	receiver := NewService(Options{Identity: b, DatabasePath: database})
	stop := start(t, receiver)
	if _, err := sender.Send(t.Context(), b.NostrPublicKey().Hex(), "free this exact receipt slot"); err != nil {
		t.Fatal(err)
	}
	packets, err := sender.WrappedEvents(t.Context())
	if err != nil || len(packets) != 1 {
		t.Fatal(err)
	}
	receipt, err := receiver.ReceiveVia(t.Context(), PathInternet, packets[0])
	if err != nil {
		t.Fatal(err)
	}
	terminal, err := sender.ReceiveVia(t.Context(), PathInternet, receipt)
	if err != nil {
		t.Fatal(err)
	}
	for index := 1; index < MaxQueued; index++ {
		_, event, err := nip17.PrepareMessage(t.Context(), "fill receipt slot "+strconv.Itoa(index), nil, a.Signer(), b.NostrPublicKey(), nil)
		if err != nil {
			t.Fatal(err)
		}
		packet, _ := event.MarshalJSON()
		if _, err := receiver.ReceiveVia(t.Context(), PathInternet, packet); err != nil {
			t.Fatal(err)
		}
	}
	_, event, err := nip17.PrepareMessage(t.Context(), "postponed private content", nil, a.Signer(), b.NostrPublicKey(), nil)
	if err != nil {
		t.Fatal(err)
	}
	packet, _ := event.MarshalJSON()
	source := "wss://pressure.example/inbox"
	if err := receiver.ReceiveInternet(t.Context(), source, packet); !errors.Is(err, errInternetDeferred) {
		t.Fatal("queue pressure did not persist a distinct unconsumed discovery", err)
	}
	if items, err := receiver.InternetInventory(t.Context(), source); err != nil || len(items) != 0 {
		t.Fatal("deferred discovery became committed consumption", items, err)
	}
	known, err := receiver.internetRecoveryInventory(t.Context(), source, true)
	if err != nil || len(known) != 1 || !known[0].deferred || known[0].ID != event.ID {
		t.Fatal("verified discovery was not retained for fair recovery", known, err)
	}
	_, unknown, err := nip17.PrepareMessage(t.Context(), `{"version":1,"message_id":"`+strings.Repeat("f", 64)+`","arrival":"internet"}`, nostr.Tags{{"d", receiptMarker}, {"e", strings.Repeat("f", 64)}}, a.Signer(), b.NostrPublicKey(), nil)
	if err != nil {
		t.Fatal(err)
	}
	invalid, _ := unknown.MarshalJSON()
	if err := receiver.ReceiveInternet(t.Context(), source, invalid); err == nil || errors.Is(err, errInternetDeferred) {
		t.Fatal("unknown control entered deferred discovery", err)
	}
	if known, err := receiver.internetRecoveryInventory(t.Context(), source, true); err != nil || len(known) != 1 {
		t.Fatal("invalid control advanced recovery", known, err)
	}
	invocation, ctx, release, err := receiver.acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var count int
	err = invocation.db.QueryRowContext(ctx, "SELECT count(*) FROM messages").Scan(&count)
	release()
	if err != nil || count != MaxQueued {
		t.Fatal("deferred message was partially delivered", count, err)
	}
	stop()
	wire, err := readStoreFile(database)
	if err != nil || bytes.Contains(wire, []byte(source)) || bytes.Contains(wire, []byte("postponed private content")) {
		t.Fatal("deferred metadata or content lost privacy", err)
	}
	restarted := NewService(Options{Identity: b, DatabasePath: database})
	start(t, restarted)
	known, err = restarted.internetRecoveryInventory(t.Context(), source, true)
	if err != nil || len(known) != 1 || !known[0].deferred {
		t.Fatal("restart lost deferred discovery", known, err)
	}
	if err := restarted.ReceiveInternet(t.Context(), source, terminal); err != nil {
		t.Fatal("full receipt queue blocked terminal proof", err)
	}
	if err := restarted.ReceiveInternet(t.Context(), source, packet); err != nil {
		t.Fatal("freed slot did not admit postponed message", err)
	}
	items, err := restarted.InternetInventory(t.Context(), source)
	if err != nil || len(items) != 2 {
		t.Fatal("actual consumption did not atomically replace discovery", items, err)
	}
	known, err = restarted.internetRecoveryInventory(t.Context(), source, true)
	if err != nil || len(known) != 2 {
		t.Fatal(err)
	}
	for _, item := range known {
		if item.deferred {
			t.Fatal("consumed packet stayed deferred")
		}
	}
}

func TestInternetRetryWorkDoesNotErasePreviouslyCommittedConsumption(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "retry.db")})
	start(t, s)
	_, event, err := nip17.PrepareMessage(t.Context(), "already consumed through this source", nil, a.Signer(), b.NostrPublicKey(), nil)
	if err != nil {
		t.Fatal(err)
	}
	packet, _ := event.MarshalJSON()
	source := "wss://pressure.example/replay"
	if err := s.ReceiveInternet(t.Context(), source, packet); err != nil {
		t.Fatal(err)
	}
	invocation, ctx, release, err := s.acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	rumor, err := s.unwrap(ctx, event)
	if err != nil {
		release()
		t.Fatal(err)
	}
	// Models a subsequent reply admission failure after this exact source commit;
	// the full-queue fixture separately exercises the real admission failure.
	err = s.deferInternet(ctx, invocation, source, event, rumor, ErrBusy)
	release()
	if !errors.Is(err, errInternetDeferred) {
		t.Fatal(err)
	}
	items, err := s.InternetInventory(t.Context(), source)
	if err != nil || len(items) != 1 {
		t.Fatal("reply retry erased a consumed packet", items, err)
	}
	known, err := s.internetRecoveryInventory(t.Context(), source, true)
	if err != nil || len(known) != 1 || !known[0].deferred || known[0].unconsumed {
		t.Fatal("consumption and reply work were conflated", known, err)
	}
	if err := s.ReceiveInternet(t.Context(), source, packet); err != nil {
		t.Fatal(err)
	}
	known, err = s.internetRecoveryInventory(t.Context(), source, true)
	if err != nil || len(known) != 1 || known[0].deferred {
		t.Fatal("successful replay did not clear only retry work", known, err)
	}
	if len(messages(t, s, a)) != 1 {
		t.Fatal("reply retry created another chat")
	}
}
