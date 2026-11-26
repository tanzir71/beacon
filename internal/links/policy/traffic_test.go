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
