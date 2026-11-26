package policy

import (
	"sync"
	"testing"
	"time"
)

func TestTrafficCreditCloseAndNativeCompletionsAreConcurrentSafe(t *testing.T) {
	budget := NewTrafficBudget()
	credit, _, _ := budget.ReserveCreditOrWait(51200)
	var completions []func(int)
	for range 512 {
		finish, ok := credit.Take(100)
		if !ok {
			t.Fatal("funded chunk refused")
		}
		completions = append(completions, finish)
	}
	start := make(chan struct{})
	var workers sync.WaitGroup
	for _, finish := range completions {
		workers.Add(1)
		go func() { defer workers.Done(); <-start; finish(50); finish(0) }()
	}
	close(start)
	credit.Close()
	workers.Wait()
	if budget.pending != 0 {
		t.Fatal("racing completion leaked or double-released pending I/O", budget.pending)
	}
	budget.mu.Lock()
	total := budget.advance(budget.latest)
	budget.mu.Unlock()
	if total != 25600 {
		t.Fatal("racing credit close changed actual usage", total)
	}
}

func TestTrafficCreditTransfersPendingBytesWithoutEarlyExpiryOrDoubleCharge(t *testing.T) {
	budget := NewTrafficBudget()
	credit, _, _ := budget.ReserveCreditOrWait(Internet().SocketBytesMinute)
	if credit == nil {
		t.Fatal("new byte credit refused")
	}
	first, ok := credit.Take(2048)
	if !ok {
		t.Fatal("funded chunk refused")
	}
	second, ok := credit.Take(1024)
	if !ok {
		t.Fatal("second chunk refused")
	}
	credit.Close()
	credit.Close()
	if _, ok := credit.Take(1); ok {
		t.Fatal("closed credit funded new I/O")
	}
	// Unallocated bytes return immediately, while actual pending I/O never ages.
	if budget.pending != 3072 {
		t.Fatal("closing credit released pending I/O", budget.pending)
	}
	budget.mu.Lock()
	budget.advance(time.Now().Add(2 * time.Minute).Unix())
	budget.mu.Unlock()
	if budget.pending != 3072 {
		t.Fatal("pending chunks expired")
	}
	first(48)
	first(2048)
	second(1024)
	if budget.pending != 0 {
		t.Fatal("completed chunks retained pending bytes", budget.pending)
	}
	budget.mu.Lock()
	total := budget.advance(budget.latest)
	budget.mu.Unlock()
	if total != 2000 {
		t.Fatal("credit did not charge exactly actual I/O once", total)
	}
}

func TestTrafficCreditSharesExistingAllowanceAndCompletionWake(t *testing.T) {
	budget := NewTrafficBudget()
	credit, _, _ := budget.ReserveCreditOrWait(Internet().SocketBytesMinute)
	if credit == nil {
		t.Fatal("credit refused")
	}
	if next, wake, due := budget.ReserveCreditOrWait(1); next != nil || wake == nil || !due.IsZero() {
		t.Fatal("pending allowance escaped shared budget")
	}
	_, wake, _ := budget.ReserveOrWait(1)
	credit.Close()
	select {
	case <-wake:
	default:
		t.Fatal("refunded credit did not wake existing waiters")
	}
	finish, ok := budget.Reserve(Internet().SocketBytesMinute)
	if !ok {
		t.Fatal("credit refund did not return original allowance")
	}
	finish(Internet().SocketBytesMinute)
}

func TestOpenTrafficCreditReusesOnlyUnusedChunkBytes(t *testing.T) {
	budget := NewTrafficBudget()
	credit, _, _ := budget.ReserveCreditOrWait(1000)
	finish, ok := credit.Take(900)
	if !ok {
		t.Fatal("chunk refused")
	}
	finish(800)
	if budget.pending != 900 {
		t.Fatal("unused bytes were released instead of retained", budget.pending)
	}
	next, ok := credit.Take(900)
	if !ok {
		t.Fatal("partial native read lost its funded remainder")
	}
	credit.Close()
	next(0)
	if budget.pending != 0 {
		t.Fatal("transferred bytes retained after completion")
	}
	budget.mu.Lock()
	total := budget.advance(budget.latest)
	budget.mu.Unlock()
	if total != 1000 {
		t.Fatal("native chunks were double charged", total)
	}
}
