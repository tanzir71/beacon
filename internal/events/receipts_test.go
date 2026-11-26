package events

import (
	"context"
	"encoding/json"
	"math"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip17"
	"github.com/tanzir71/beacon/internal/identity"
)

func receiptPacket(t *testing.T, author, recipient *identity.Identity, id string, kind PathKind, mutate func(*receiptBody, *nostr.Tags)) []byte {
	t.Helper()
	body := receiptBody{Version: 1, MessageID: id, Arrival: kind}
	tags := nostr.Tags{{"d", receiptMarker}, {"e", id}}
	if mutate != nil {
		mutate(&body, &tags)
	}
	content, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	_, wrap, err := nip17.PrepareMessage(t.Context(), string(content), tags, author.Signer(), recipient.NostrPublicKey(), nil)
	if err != nil {
		t.Fatal(err)
	}
	packet, err := json.Marshal(wrap)
	if err != nil {
		t.Fatal(err)
	}
	return packet
}

func TestReceiptConfirmsWhileForwardingResultStillPending(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	receiver := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	start(t, receiver)
	arrival := make(chan []byte, 1)
	finish := make(chan struct{})
	var release sync.Once
	defer release.Do(func() { close(finish) })
	database := filepath.Join(t.TempDir(), "a.db")
	sender := NewService(Options{Identity: a, DatabasePath: database, Paths: func(context.Context, string) ([]DeliveryPath, error) {
		return []DeliveryPath{{Kind: PathInternet, Deliver: func(ctx context.Context, _ string, payload []byte) (DeliveryResult, error) {
			receipt, err := receiver.ReceiveVia(ctx, PathInternet, payload)
			if err != nil {
				return DeliveryResult{}, err
			}
			arrival <- receipt
			select {
			case <-ctx.Done():
				return DeliveryResult{}, ctx.Err()
			case <-finish:
				return DeliveryResult{Accepted: true}, nil
			}
		}}}, nil
	}})
	stop := start(t, sender)
	sent, err := sender.Send(t.Context(), b.NostrPublicKey().Hex(), "Receipt before the forwarding service replies")
	if err != nil {
		t.Fatal(err)
	}
	var receipt []byte
	select {
	case receipt = <-arrival:
	case <-time.After(time.Second):
		t.Fatal("forwarded message did not arrive")
	}
	before := messages(t, sender, b)[0]
	if before.Status != "queued" || before.Paths[0].Status != "attempting" {
		t.Fatal("forwarding alone claimed arrival", before)
	}
	if err := sender.ReceiveWrapped(t.Context(), receipt); err != nil {
		t.Fatal(err)
	}
	confirmed := messages(t, sender, b)[0]
	if confirmed.Status != "delivered" || confirmed.FirstPath != PathInternet || confirmed.Path != "internet" || len(confirmed.Receipts) != 1 || confirmed.ConfirmedAt <= 0 {
		t.Fatal("authenticated receipt did not confirm arrival", confirmed)
	}
	if confirmed.Paths[0].Status != "attempting" || confirmed.Paths[0].Outcomes.Delivered != 0 {
		t.Fatal("a receipt invented a callback result", confirmed)
	}
	release.Do(func() { close(finish) })
	eventually(t, func() bool { return messages(t, sender, b)[0].Paths[0].Status == "accepted" })
	after := messages(t, sender, b)[0]
	if after.Status != "delivered" || after.ConfirmedAt != confirmed.ConfirmedAt || after.Receipts[0] != confirmed.Receipts[0] || after.Paths[0].Outcomes.Accepted != 1 {
		t.Fatal("late callback lost receipt or history", after)
	}
	if err := sender.Receive(t.Context(), b.NostrPublicKey().Hex(), receipt); err != nil {
		t.Fatal("direct transport could not return the same authenticated receipt", err)
	}
	if len(messages(t, sender, b)) != 1 || len(messages(t, receiver, a)) != 1 {
		t.Fatal("a control receipt appeared as a conversation message")
	}
	stop()
	restarted := NewService(Options{Identity: a, DatabasePath: database})
	start(t, restarted)
	stored := messages(t, restarted, b)[0]
	if stored.ID != sent.ID || stored.Status != "delivered" || len(stored.Receipts) != 1 || stored.Receipts[0] != confirmed.Receipts[0] {
		t.Fatal("receipt evidence did not survive restart", stored)
	}
	reply, err := restarted.ReceiveVia(t.Context(), PathBeacon, receipt)
	if err != nil || len(reply) == 0 {
		t.Fatal("forwarded receipt did not produce terminal consumption proof", err)
	}
	if next, err := receiver.ReceiveVia(t.Context(), PathBeacon, reply); err != nil || len(next) != 0 {
		t.Fatal("terminal proof generated an acknowledgement loop", len(next), err)
	}
}

func TestReceiptRejectsUnrelatedAuthorsBindingsAndMalformedControls(t *testing.T) {
	a, b, stranger := newIdentity(t), newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "events.db")})
	start(t, s)
	m, err := s.Send(t.Context(), b.NostrPublicKey().Hex(), "Authenticate the recipient, not the forwarding computer")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name              string
		author, recipient *identity.Identity
		id                string
		mutate            func(*receiptBody, *nostr.Tags)
	}{
		{name: "wrong author", author: stranger, recipient: a, id: m.ID},
		{name: "wrong recipient", author: b, recipient: stranger, id: m.ID},
		{name: "unknown message", author: b, recipient: a, id: strings.Repeat("f", 64)},
		{name: "noncanonical id", author: b, recipient: a, id: strings.ToUpper(m.ID)},
		{name: "wrong version", author: b, recipient: a, id: m.ID, mutate: func(body *receiptBody, _ *nostr.Tags) { body.Version = 2 }},
		{name: "unknown path", author: b, recipient: a, id: m.ID, mutate: func(body *receiptBody, _ *nostr.Tags) { body.Arrival = "made-up" }},
		{name: "wrong event binding", author: b, recipient: a, id: m.ID, mutate: func(_ *receiptBody, tags *nostr.Tags) { (*tags)[1][1] = strings.Repeat("e", 64) }},
		{name: "duplicate marker", author: b, recipient: a, id: m.ID, mutate: func(_ *receiptBody, tags *nostr.Tags) { *tags = append(*tags, nostr.Tag{"d", receiptMarker}) }},
		{name: "extra tag", author: b, recipient: a, id: m.ID, mutate: func(_ *receiptBody, tags *nostr.Tags) { *tags = append(*tags, nostr.Tag{"x", "extra"}) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			packet := receiptPacket(t, test.author, test.recipient, test.id, PathInternet, test.mutate)
			if err := s.ReceiveWrapped(t.Context(), packet); err == nil {
				t.Fatal("accepted an invalid receipt")
			}
			if got := messages(t, s, b); len(got) != 1 || got[0].Status != "queued" || len(got[0].Receipts) != 0 {
				t.Fatal("invalid receipt mutated the conversation", got)
			}
		})
	}
	packet := receiptPacket(t, b, a, m.ID, PathInternet, nil)
	if err := s.Receive(t.Context(), stranger.NostrPublicKey().Hex(), packet); err == nil {
		t.Fatal("authenticated transport sender was ignored")
	}
	if err := s.ReceiveWrapped(t.Context(), packet); err != nil {
		t.Fatal(err)
	}
	if got := messages(t, s, b)[0]; got.FirstPath != PathInternet || got.Status != "delivered" || len(got.Paths) != 0 || len(got.Receipts) != 1 {
		t.Fatal("receipt for an externally forwarded queued message fabricated an offer", got)
	}
}

func TestReceiptRegenerationDeduplicationAndCommitBoundary(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	start(t, s)
	packet := prepare(t, a, b, "Persist once and regenerate a lost receipt")
	for range 3 {
		reply, err := s.ReceiveVia(t.Context(), PathInternetMailbox, packet)
		if err != nil || len(reply) == 0 {
			t.Fatal("duplicate failed to regenerate a receipt", err)
		}
	}
	if got := messages(t, s, a); len(got) != 1 || got[0].Path != "internet" {
		t.Fatal("duplicate or invented arrival provenance", got)
	}
	if reply, err := s.ReceiveVia(t.Context(), "unknown", packet); err == nil || len(reply) != 0 {
		t.Fatal("unknown forwarding lane generated a receipt")
	}
	// A receipt must never escape when the message transaction is rolled back.
	if _, err := s.active.db.ExecContext(t.Context(), `CREATE TRIGGER reject_message BEFORE INSERT ON messages BEGIN SELECT RAISE(ABORT,'full'); END`); err != nil {
		t.Fatal(err)
	}
	if reply, err := s.ReceiveVia(t.Context(), PathInternet, prepare(t, a, b, "Must not be acknowledged")); err == nil || len(reply) != 0 {
		t.Fatal("receipt escaped before durable commit", len(reply), err)
	}
	if len(messages(t, s, a)) != 1 {
		t.Fatal("failed transaction became visible")
	}
}

func TestReceiptEvidenceIsBoundedIdempotentAndPreservesFirstPath(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "a.db")})
	start(t, s)
	m, err := s.Send(t.Context(), b.NostrPublicKey().Hex(), "All authenticated receipt lanes")
	if err != nil {
		t.Fatal(err)
	}
	var first DeviceReceipt
	for index, kind := range []PathKind{PathInternetMailbox, PathBeacon, PathInternet, PathBeaconMailbox} {
		packet := receiptPacket(t, b, a, m.ID, kind, nil)
		for range 4 {
			if err := s.ReceiveWrapped(t.Context(), packet); err != nil {
				t.Fatal(err)
			}
		}
		got := messages(t, s, b)[0]
		if index == 0 {
			first = got.Receipts[0]
		}
		if len(got.Receipts) != index+1 || got.FirstPath != PathInternetMailbox || got.Path != "internet" || got.ConfirmedAt != first.ReceivedAt || len(got.Paths) != 0 {
			t.Fatal("receipt replay grew state, changed first arrival or invented offers", got)
		}
	}
	good := messages(t, s, b)[0]
	for _, corrupt := range []func(*Message){
		func(m *Message) { m.Receipts = append(m.Receipts, m.Receipts[0]) },
		func(m *Message) { m.Receipts[0].ReceivedAt = 0 },
		func(m *Message) { m.Receipts[0].ID = strings.Repeat("A", 64) },
		func(m *Message) { m.Receipts[0].Kind = "unknown" },
		func(m *Message) { m.Status = "queued" },
		func(m *Message) { m.ConfirmedAt = -1 },
	} {
		value := good
		value.Receipts = append([]DeviceReceipt(nil), good.Receipts...)
		corrupt(&value)
		encoded, err := s.encrypt(t.Context(), value)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.decrypt(t.Context(), value.ID, encoded); err == nil {
			t.Fatal("invalid encrypted receipt evidence was accepted", value)
		}
	}
}

func TestReceiptControlRequiresCanonicalBodyAndReservedMarker(t *testing.T) {
	id := strings.Repeat("a", 64)
	pub := newIdentity(t).NostrPublicKey()
	body := receiptBody{Version: 1, MessageID: id, Arrival: PathBeacon}
	content, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	rumor := nostr.Event{Content: string(content), Tags: nostr.Tags{{"d", receiptMarker}, {"e", id}, {"p", pub.Hex()}}}
	if _, err := parseReceipt(rumor, pub); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{string(content) + " ", string(content) + "{}", strings.Replace(string(content), `"version":1`, `"version":2,"version":1`, 1), strings.Replace(string(content), `"version":1`, `"version":1,"extra":true`, 1), strings.Replace(string(content), `"version":1`, `"Version":1`, 1)} {
		invalid := rumor
		invalid.Content = value
		if _, err := parseReceipt(invalid, pub); err == nil {
			t.Fatal("ambiguous or extended receipt content accepted", value)
		}
	}
	// Ordinary user text containing the JSON body is still an ordinary message.
	if isReceipt(nostr.Event{Content: string(content)}) {
		t.Fatal("receipt detection interpreted user content")
	}
	if !isReceipt(nostr.Event{Tags: nostr.Tags{{"d", "beacon/receipt/v2"}}}) {
		t.Fatal("an unknown reserved control version could become chat text")
	}
}

func TestReceiptMetadataFitsOriginalWorstCaseEncryptedRecordBound(t *testing.T) {
	a := newIdentity(t)
	s := NewService(Options{Identity: a})
	m := Message{ID: strings.Repeat("a", 64), From: a.NostrPublicKey().Hex(), To: a.NostrPublicKey().Hex(), Body: strings.Repeat("\x01", MaxBodyBytes), Status: "delivered", Path: "beacon", FirstPath: PathBeacon, ConfirmedAt: math.MaxInt64}
	for _, kind := range []PathKind{PathBeacon, PathBeaconMailbox, PathInternet, PathInternetMailbox} {
		path := PathOutcome{Kind: kind, Status: "accepted", Offers: math.MaxUint64, StartedAt: math.MaxInt64, FinishedAt: math.MaxInt64, Outcomes: OutcomeCounts{Accepted: math.MaxUint64}}
		for index := range MaxPathHistory {
			path.Recent = append(path.Recent, PathAttempt{Offer: math.MaxUint64 - uint64(MaxPathHistory-1-index), Status: "accepted", StartedAt: math.MaxInt64, FinishedAt: math.MaxInt64})
		}
		m.Paths = append(m.Paths, path)
		m.Receipts = append(m.Receipts, DeviceReceipt{Kind: kind, ID: strings.Repeat("f", 64), ReceivedAt: math.MaxInt64})
	}
	encoded, err := s.encrypt(t.Context(), m)
	if err != nil || len(encoded) > maxRecordBytes {
		t.Fatal("receipt metadata weakened the existing record bound", len(encoded), err)
	}
	if _, err := s.decrypt(t.Context(), m.ID, encoded); err != nil {
		t.Fatal("bounded receipt metadata did not authenticate", err)
	}
}
