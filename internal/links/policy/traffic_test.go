package policy

import (
	"testing"
	"time"
)

func TestTrafficBudgetIsSharedRollingAndRefundsOnlyUnusedReservations(t *testing.T) {
	budget := NewTrafficBudget()
	now := time.Now().Add(time.Hour)
	refund, ok := budget.reserveAt(1000, now)
	if !ok {
		t.Fatal("initial admission")
	}
	refund(500)
	refund(500) // A repeated cleanup cannot refill another caller's allowance.
	finish, ok := budget.reserveAt(Internet().SocketBytesMinute-500, now)
	if !ok {
		t.Fatal("unused bytes not refunded")
	}
	finish(0)
	if _, ok := budget.reserveAt(1, now.Add(60*time.Second)); ok {
		t.Fatal("minute boundary refilled a rolling window")
	}
	if _, ok := budget.reserveAt(1, now.Add(-time.Hour)); ok {
		t.Fatal("clock rollback refilled traffic")
	}
	if _, ok := budget.reserveAt(1, now.Add(61*time.Second)); !ok {
		t.Fatal("expired window remained full")
	}
	if _, ok := budget.reserveAt(Internet().SocketBytesMinute+1, now.Add(time.Hour)); ok {
		t.Fatal("oversized reservation")
	}
}

func TestPendingReadCannotExpireBeforeItsBytesArrive(t *testing.T) {
	budget := NewTrafficBudget()
	now := time.Now().Add(time.Hour)
	finish, ok := budget.reserveAt(Internet().SocketBytesMinute, now)
	if !ok {
		t.Fatal("initial reservation")
	}
	if _, ok := budget.reserveAt(1, now.Add(2*time.Minute)); ok {
		t.Fatal("pending read expired before its bytes arrived")
	}
	finish(0)
	if _, ok := budget.reserveAt(1, now.Add(2*time.Minute)); ok {
		t.Fatal("old read was not charged at completion")
	}
	if _, ok := budget.reserveAt(1, now.Add(2*time.Minute+61*time.Second)); !ok {
		t.Fatal("completed read never expired")
	}
}

func TestTrafficWaitReportsRefundsAndConservativeWindowWithoutGrantingBytes(t *testing.T) {
	budget := NewTrafficBudget()
	finish, ok := budget.Reserve(Internet().SocketBytesMinute)
	if !ok {
		t.Fatal("initial reservation")
	}
	grant, changed, retryAt := budget.ReserveOrWait(1)
	if grant != nil || changed == nil || !retryAt.IsZero() {
		t.Fatal("pending I/O expired or waiting granted bytes")
	}
	finish(1)
	select {
	case <-changed:
	default:
		t.Fatal("unused reservation did not wake a bounded waiter")
	}
	grant, changed, retryAt = budget.ReserveOrWait(1)
	if grant == nil || changed != nil || !retryAt.IsZero() {
		t.Fatal("refunded byte was unavailable")
	}
	grant(0)
	grant, changed, retryAt = budget.ReserveOrWait(1)
	if grant != nil || changed == nil || retryAt.IsZero() || time.Until(retryAt) < 59*time.Second || time.Until(retryAt) > 62*time.Second {
		t.Fatal("completed bytes did not retain the full conservative window", retryAt)
	}
	if _, ok := budget.Reserve(1); ok {
		t.Fatal("wait observation refilled the allowance")
	}
	grant, changed, retryAt = budget.ReserveOrWait(Internet().SocketBytesMinute + 1)
	if grant != nil || changed != nil || !retryAt.IsZero() {
		t.Fatal("invalid request became waiting work")
	}
}
