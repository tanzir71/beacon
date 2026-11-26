package events

import (
	"path/filepath"
	"testing"
)

func TestInternetAdmissionChangesBroadcastOnlyAfterCommittedCapacityRelease(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	sender := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "a.db")})
	start(t, sender)
	receiver := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	stop := start(t, receiver)
	if _, err := sender.Send(t.Context(), b.NostrPublicKey().Hex(), "wake every owned source after commit"); err != nil {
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
	if _, err := sender.ReceiveVia(t.Context(), PathInternet, receipt); err != nil {
		t.Fatal(err)
	}
	offers, err := receiver.PendingReceipts(t.Context())
	if err != nil || len(offers) != 1 {
		t.Fatal(err)
	}
	scope, _, release, err := receiver.acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	release()
	first, err := receiver.recoveryChanges(t.Context(), scope)
	if err != nil {
		t.Fatal(err)
	}
	second, err := receiver.recoveryChanges(t.Context(), scope)
	if err != nil || first != second {
		t.Fatal("sources did not share a broadcast generation", err)
	}
	if applied, err := receiver.AcknowledgeReceipt(t.Context(), offers[0]); err != nil || !applied {
		t.Fatal(err)
	}
	for _, signal := range []<-chan struct{}{first, second} {
		select {
		case <-signal:
		default:
			t.Fatal("committed release did not wake all sources")
		}
	}
	next, err := receiver.recoveryChanges(t.Context(), scope)
	if err != nil || next == first {
		t.Fatal("released generation stayed current", err)
	}
	if applied, err := receiver.AcknowledgeReceipt(t.Context(), offers[0]); err != nil || applied {
		t.Fatal(err)
	}
	select {
	case <-next:
		t.Fatal("stale completion generated capacity work")
	default:
	}
	stop()
	start(t, receiver)
	if _, err := receiver.recoveryChanges(t.Context(), scope); err == nil {
		t.Fatal("retired store scope observed replacement admission state")
	}
	if _, err := receiver.internetRecoveryInventoryFor(t.Context(), "wss://scope.example/inbox", true, scope); err == nil {
		t.Fatal("retired source queried replacement inventory")
	}
	if err := receiver.receiveInternetFor(t.Context(), "wss://scope.example/inbox", packets[0], scope); err == nil {
		t.Fatal("retired source received into replacement store")
	}
}
