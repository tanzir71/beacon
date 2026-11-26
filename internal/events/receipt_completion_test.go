package events

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"sync/atomic"
	"testing"

	"fiatjaf.com/nostr"
)

func TestReceiptConsumptionProducesTerminalProofAndRetiresExactReturn(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	sender := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "a.db")})
	start(t, sender)
	receiver := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	start(t, receiver)
	m, err := sender.Send(t.Context(), b.NostrPublicKey().Hex(), "Prove consumption before retiring the receipt")
	if err != nil {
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
	before, err := receiver.PendingReceipts(t.Context())
	if err != nil || len(before) != 1 {
		t.Fatal("no original return", err)
	}
	completion, err := sender.ReceiveVia(t.Context(), PathInternet, receipt)
	if err != nil || len(completion) == 0 {
		t.Fatal("no durable consumption proof", err)
	}
	queued, err := sender.PendingReceiptCompletions(t.Context())
	if err != nil || len(queued) != 1 || !bytes.Equal(queued[0].Payload, completion) || queued[0].Recipient != b.NostrPublicKey().Hex() {
		t.Fatal("terminal control not committed with delivery", err)
	}
	if applied, err := sender.AcknowledgeReceipt(t.Context(), queued[0]); err == nil || applied {
		t.Fatal("terminal-control lease retired the wrong queue")
	}
	var completionWrap nostr.Event
	if err := json.Unmarshal(completion, &completionWrap); err != nil {
		t.Fatal(err)
	}
	rumor, err := receiver.unwrap(t.Context(), completionWrap)
	if err != nil || !isReceipt(rumor) || !isReceiptCompletion(rumor) {
		t.Fatal("terminal format escaped the reserved receipt namespace", err)
	}
	if _, err := parseReceipt(rumor, b.NostrPublicKey()); err == nil {
		t.Fatal("legacy receipt parser accepted a terminal control as an ordinary receipt")
	}
	if reply, err := receiver.ReceiveVia(t.Context(), PathInternet, completion); err != nil || len(reply) != 0 {
		t.Fatal("terminal proof caused an acknowledgement loop", err)
	}
	remaining, err := receiver.PendingReceipts(t.Context())
	if err != nil || len(remaining) != 0 {
		t.Fatal("qualified proof did not retire return", err)
	}
	if applied, err := receiver.AcknowledgeReceipt(t.Context(), before[0]); err != nil || applied {
		t.Fatal("late path completion changed a consumed return", applied, err)
	}
	if _, err := receiver.ReceiveVia(t.Context(), PathInternet, packets[0]); err != nil {
		t.Fatal(err)
	}
	remaining, err = receiver.PendingReceipts(t.Context())
	if err != nil || len(remaining) != 0 {
		t.Fatal("duplicate original resurrected a proven-consumed return", err)
	}
	if err := receiver.ReceiveWrapped(t.Context(), completion); err != nil {
		t.Fatal("terminal replay was not idempotent", err)
	}
	if got := messages(t, sender, b); len(got) != 1 || got[0].ID != m.ID || got[0].Status != "delivered" || len(got[0].Receipts) != 1 {
		t.Fatal("controls changed chat or arrival evidence", got)
	}
	if len(messages(t, receiver, a)) != 1 {
		t.Fatal("completion appeared in chat")
	}
	var outer nostr.Event
	if err := json.Unmarshal(completion, &outer); err != nil || !outer.VerifySignature() || bytes.Contains(completion, []byte(m.Body)) {
		t.Fatal("completion is not a private SDK gift wrap", err)
	}
}

func TestReceiptCompletionPacketSurvivesRestartAndReceiptReplay(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	database := filepath.Join(t.TempDir(), "a.db")
	sender := NewService(Options{Identity: a, DatabasePath: database})
	stop := start(t, sender)
	receiver := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	start(t, receiver)
	if _, err := sender.Send(t.Context(), b.NostrPublicKey().Hex(), "Keep the exact terminal packet private and replayable"); err != nil {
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
	first, err := sender.ReceiveVia(t.Context(), PathInternet, receipt)
	if err != nil || len(first) == 0 {
		t.Fatal(err)
	}
	stop()
	wire, err := readStoreFile(database)
	if err != nil || bytes.Contains(wire, first) || bytes.Contains(wire, []byte(receiptCompletionMarker)) {
		t.Fatal("terminal packet/metadata left encryption", err)
	}
	restarted := NewService(Options{Identity: a, DatabasePath: database})
	stopRestarted := start(t, restarted)
	queued, err := restarted.PendingReceiptCompletions(t.Context())
	if err != nil || len(queued) != 1 || !bytes.Equal(first, queued[0].Payload) {
		t.Fatal("restart lost the canonical terminal packet", err)
	}
	second, err := restarted.ReceiveVia(t.Context(), PathInternet, receipt)
	if err != nil || !bytes.Equal(first, second) {
		t.Fatal("receipt replay regenerated terminal ciphertext", err)
	}
	queued[0].Payload[0] ^= 1
	again, err := restarted.PendingReceiptCompletions(t.Context())
	if err != nil || len(again) != 1 || !bytes.Equal(first, again[0].Payload) {
		t.Fatal("snapshot shared control bytes", err)
	}
	stopRestarted()
	var offered atomic.Int32
	worker := NewService(Options{Identity: a, DatabasePath: database, Paths: func(context.Context, string) ([]DeliveryPath, error) {
		return []DeliveryPath{{Kind: PathInternet, Deliver: func(ctx context.Context, recipient string, packet []byte) (DeliveryResult, error) {
			offered.Add(1)
			if recipient != b.NostrPublicKey().Hex() || !bytes.Equal(packet, first) {
				return DeliveryResult{}, ErrStore
			}
			response, err := receiver.ReceiveVia(ctx, PathInternet, packet)
			if err != nil || len(response) != 0 {
				return DeliveryResult{}, errReceipt
			}
			return DeliveryResult{Accepted: true}, nil
		}}}, nil
	}})
	start(t, worker)
	eventually(t, func() bool {
		values, err := receiver.PendingReceipts(t.Context())
		return err == nil && len(values) == 0
	})
	eventually(t, func() bool {
		values, err := worker.PendingReceiptCompletions(t.Context())
		return err == nil && len(values) == 0
	})
	if offered.Load() != 1 || len(messages(t, worker, b)) != 1 || len(messages(t, receiver, a)) != 1 {
		t.Fatal("crash retry regenerated packets, controls or messages", offered.Load())
	}
	replayed, err := worker.ReceiveVia(t.Context(), PathInternet, receipt)
	if err != nil || !bytes.Equal(first, replayed) {
		t.Fatal("completed terminal cache could not replay exact ciphertext", err)
	}
	eventually(t, func() bool {
		values, err := worker.PendingReceiptCompletions(t.Context())
		return err == nil && len(values) == 0 && offered.Load() == 2
	})
}
