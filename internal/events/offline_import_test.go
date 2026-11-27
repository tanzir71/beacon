package events

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"testing"
)

func offlineTestID(n int) string { return fmt.Sprintf("%064x", n) }

func TestOfflineImportConfirmsOnlyConsumptionAndRetiresBothReturnQueues(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "a.db")})
	r := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	stopS, stopR := start(t, s), start(t, r)
	m, err := s.Send(t.Context(), b.NostrPublicKey().Hex(), "USB must prove actual device consumption")
	if err != nil {
		t.Fatal(err)
	}
	original := offlinePackets(t, s, 1)
	result, err := r.ImportOffline(t.Context(), offlineTestID(1), original)
	if err != nil || !result.Completed || result.Processed != 1 || result.AlreadyApplied {
		t.Fatal("original import", result, err)
	}
	if got := messages(t, r, a); len(got) != 1 || got[0].Path != string(PathBundle) || got[0].Body != m.Body {
		t.Fatal("recipient did not record truthful USB arrival", got)
	}
	if got := messages(t, s, b)[0]; got.Status != "queued" {
		t.Fatal("export/import elsewhere invented sender delivery", got)
	}
	receipts := offlinePackets(t, r, 1)
	beforeR := offlineQueueState(t, r)
	if result, err := r.ImportOffline(t.Context(), offlineTestID(1), original); err != nil || !result.AlreadyApplied || result.Processed != 0 || beforeR != offlineQueueState(t, r) {
		t.Fatal("duplicate import rearmed a return", result, err)
	}
	if result, err := s.ImportOffline(t.Context(), offlineTestID(2), receipts); err != nil || !result.Completed || result.Processed != 1 {
		t.Fatal("recipient receipt import", result, err)
	}
	if got := messages(t, s, b)[0]; got.Status != "delivered" || got.FirstPath != PathBundle || got.Path != "beacon" || len(got.Receipts) != 1 || len(got.Paths) != 0 {
		t.Fatal("manual arrival became a live offer or false mailbox", got)
	}
	completions := offlinePackets(t, s, 1)
	if result, err := r.ImportOffline(t.Context(), offlineTestID(3), completions); err != nil || !result.Completed {
		t.Fatal("terminal consumption import", result, err)
	}
	offlinePackets(t, r, 0)
	proofs, err := r.ExportOfflineProofs(t.Context())
	if err != nil || len(proofs) == 0 {
		t.Fatal("no durable exact terminal-consumption proof", err)
	}
	// Merely exporting a proof cannot retire the sender's completion queue.
	offlinePackets(t, s, 1)
	if count, err := s.ApplyOfflineProofs(t.Context(), proofs); err != nil || count != 1 {
		t.Fatal("authenticated recipient did not retire exact terminal", count, err)
	}
	offlinePackets(t, s, 0)
	beforeS, beforeR := offlineQueueState(t, s), offlineQueueState(t, r)
	if count, err := s.ApplyOfflineProofs(t.Context(), proofs); err != nil || count != 0 || beforeS != offlineQueueState(t, s) {
		t.Fatal("duplicate passive proof changed state", count, err)
	}
	stopS()
	stopR()
	start(t, s)
	start(t, r)
	if beforeS != offlineQueueState(t, s) || beforeR != offlineQueueState(t, r) {
		t.Fatal("restart changed private proof/queue ownership")
	}
	for _, item := range []struct {
		service *Service
		id      int
		packets [][]byte
	}{{r, 1, original}, {s, 2, receipts}, {r, 3, completions}} {
		if result, err := item.service.ImportOffline(t.Context(), offlineTestID(item.id), item.packets); err != nil || !result.AlreadyApplied || result.Processed != 0 {
			t.Fatal("restart lost application checkpoint", result, err)
		}
	}
	again, err := r.ExportOfflineProofs(t.Context())
	if err != nil || !bytes.Equal(proofs, again) || beforeS != offlineQueueState(t, s) || beforeR != offlineQueueState(t, r) {
		t.Fatal("old files rearmed completed work or regenerated proofs", err)
	}
}

func TestOfflineImportCheckpointsOnlyCommittedPacketsAndResumesAfterFailure(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "a.db")})
	r := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	start(t, s)
	start(t, r)
	for index := range 2 {
		if _, err := s.Send(t.Context(), b.NostrPublicKey().Hex(), fmt.Sprintf("atomic offline packet %d", index)); err != nil {
			t.Fatal(err)
		}
	}
	packets := offlinePackets(t, s, 2)
	if _, err := r.active.db.ExecContext(t.Context(), `CREATE TRIGGER stop_second_offline_return BEFORE INSERT ON receipt_outbox
		WHEN (SELECT count(*) FROM receipt_outbox)=1 BEGIN SELECT RAISE(ABORT,'injected second return failure'); END`); err != nil {
		t.Fatal(err)
	}
	result, err := r.ImportOffline(t.Context(), offlineTestID(4), packets)
	if err == nil || result.Completed || result.Next != 1 || result.Processed != 1 || len(messages(t, r, a)) != 1 {
		t.Fatal("failed packet committed a message/checkpoint or lost prefix", result, err)
	}
	before := offlineQueueState(t, r)
	if result, err := r.ImportOffline(t.Context(), offlineTestID(4), packets); err == nil || result.Next != 1 || result.Processed != 0 || before != offlineQueueState(t, r) {
		t.Fatal("retry reapplied prefix or advanced failed packet", result, err)
	}
	if _, err := r.active.db.ExecContext(t.Context(), "DROP TRIGGER stop_second_offline_return"); err != nil {
		t.Fatal(err)
	}
	if result, err := r.ImportOffline(t.Context(), offlineTestID(4), packets); err != nil || !result.Completed || result.Next != 2 || result.Processed != 1 || len(messages(t, r, a)) != 2 {
		t.Fatal("retry did not resume exact committed position", result, err)
	}
	before = offlineQueueState(t, r)
	if _, err := r.ImportOffline(t.Context(), offlineTestID(4), packets[:1]); err == nil || before != offlineQueueState(t, r) {
		t.Fatal("same archive identity accepted a different packet set", err)
	}
}

func TestOfflineBundleArrivalCannotBeOfferedAsALiveDeliveryLane(t *testing.T) {
	s := NewService(Options{Identity: newIdentity(t), DatabasePath: filepath.Join(t.TempDir(), "a.db"), Paths: func(context.Context, string) ([]DeliveryPath, error) {
		return []DeliveryPath{{Kind: PathBundle, Deliver: func(context.Context, string, []byte) (DeliveryResult, error) {
			t.Error("manual arrival invoked a live callback")
			return DeliveryResult{}, nil
		}}}, nil
	}})
	if _, err := s.deliveryPaths(t.Context(), newIdentity(t).NostrPublicKey().Hex()); err == nil || MaxDeliveryPaths != 4 {
		t.Fatal("USB became a fifth live lane", err)
	}
	if _, err := s.ReceiveVia(t.Context(), PathBundle, nil); err == nil {
		t.Fatal("a live forwarding adapter could claim manual USB arrival")
	}
}
