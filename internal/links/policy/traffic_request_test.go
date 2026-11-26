package policy

import (
	"sync"
	"testing"
	"time"
)

func TestTrafficRequestsLeaveBytesForUnfinishedSourceHandshakes(t *testing.T) {
	b := NewTrafficBudget()
	var finishes []func()
	for range Internet().InternetConnections {
		finish, ok := b.BeginHandshake()
		if !ok {
			t.Fatal("bounded handshake refused")
		}
		finishes = append(finishes, finish)
		defer finish()
	}
	if finish, ok := b.BeginHandshake(); ok {
		finish()
		t.Fatal("handshake gate exceeded physical source ceiling")
	}
	request := b.NewCreditRequest(40000)
	defer request.Close()
	if credit, wake, due := request.ReserveOrWait(); credit != nil || wake == nil || !due.IsZero() {
		t.Fatal("recovery consumed unfinished handshake allowance")
	}
	if credit, _, _ := b.ReserveCreditOrWait(1); credit != nil {
		credit.Close()
		t.Fatal("unqueued exchange bypassed handshake priority")
	}
	native, ok := b.Reserve(1000)
	if !ok {
		t.Fatal("handshake priority blocked native socket work")
	}
	native(1000)
	for _, finish := range finishes {
		finish()
		finish()
	}
	credit, _, _ := request.ReserveOrWait()
	if credit == nil {
		t.Fatal("last handshake did not release recovery admission")
	}
	credit.Close()
	if snapshot := b.Snapshot(); snapshot.StartingConnections != 0 || snapshot.PendingBytes != 0 || snapshot.WaitingExchanges != 0 {
		t.Fatal("handshake/credit cleanup retained admission", snapshot)
	}
}

func TestTrafficRequestsPreventNewExchangesFromBarging(t *testing.T) {
	b := NewTrafficBudget()
	finish, ok := b.Reserve(Internet().SocketBytesMinute)
	if !ok {
		t.Fatal("initial hold refused")
	}
	defer finish(Internet().SocketBytesMinute)
	first, second := b.NewCreditRequest(50000), b.NewCreditRequest(1000)
	if first == nil || second == nil {
		t.Fatal("bounded requests refused")
	}
	defer first.Close()
	defer second.Close()
	if credit, wake, due := first.ReserveOrWait(); credit != nil || wake == nil || !due.IsZero() {
		t.Fatal("pending hold expired or granted credit")
	}
	finish(Internet().SocketBytesMinute)
	if credit, _, _ := b.ReserveCreditOrWait(1); credit != nil {
		credit.Close()
		t.Fatal("fresh maintenance barged ahead of waiting exchanges")
	}
	if credit, wake, due := second.ReserveOrWait(); credit != nil || wake == nil || !due.IsZero() {
		t.Fatal("smaller newer request bypassed the head")
	}
	credit, _, _ := first.ReserveOrWait()
	if credit == nil {
		t.Fatal("oldest request did not receive returned bytes")
	}
	defer credit.Close()
	next, _, _ := second.ReserveOrWait()
	if next == nil {
		t.Fatal("next request failed despite sufficient remaining allowance")
	}
	defer next.Close()
	if snap := b.Snapshot(); snap.WaitingExchanges != 0 || snap.PendingBytes != 51000 {
		t.Fatal("queue granted bytes twice or retained admitted requests", snap)
	}
	if again, wake, _ := first.ReserveOrWait(); again != nil || wake != nil {
		t.Fatal("completed request granted another credit")
	}
}

func TestTrafficRequestsAllowBoundedSmallWorkWhileTheOldestCannotFit(t *testing.T) {
	b := NewTrafficBudget()
	spent, _ := b.Reserve(40000)
	spent(0)
	head := b.NewCreditRequest(40000)
	defer head.Close()
	for range Internet().InternetConnections - 1 {
		small := b.NewCreditRequest(1000)
		if small == nil {
			t.Fatal("small receipt request refused")
		}
		credit, _, _ := small.ReserveOrWait()
		small.Close()
		if credit == nil {
			t.Fatal("unaffordable recovery blocked affordable receipt work")
		}
		credit.Close()
	}
	newer := b.NewCreditRequest(1000)
	defer newer.Close()
	if credit, _, _ := newer.ReserveOrWait(); credit != nil {
		credit.Close()
		t.Fatal("small work could bypass the oldest without bound")
	}
	b.mu.Lock()
	b.advance(b.latest + Internet().TrafficWindowSeconds)
	b.mu.Unlock()
	if credit, _, _ := newer.ReserveOrWait(); credit != nil {
		credit.Close()
		t.Fatal("new work barged after the oldest became affordable")
	}
	credit, _, _ := head.ReserveOrWait()
	if credit == nil {
		t.Fatal("bounded bypasses starved the old large request")
	}
	credit.Close()
	credit, _, _ = newer.ReserveOrWait()
	if credit == nil {
		t.Fatal("serving the oldest did not release younger work")
	}
	credit.Close()
}

func TestTrafficRequestCancellationIsBoundedAndWakesTheNextOwner(t *testing.T) {
	b := NewTrafficBudget()
	finish, _ := b.Reserve(Internet().SocketBytesMinute)
	defer finish(Internet().SocketBytesMinute)
	var requests []*TrafficRequest
	for range Internet().InternetConnections {
		request := b.NewCreditRequest(1000)
		if request == nil {
			t.Fatal("request ceiling too small")
		}
		requests = append(requests, request)
		defer request.Close()
	}
	for _, size := range []int{0, -1, Internet().SocketBytesMinute + 1, 1} {
		if request := b.NewCreditRequest(size); request != nil {
			request.Close()
			t.Fatal("invalid/excess request escaped fixed queue")
		}
	}
	_, wake, _ := requests[1].ReserveOrWait()
	requests[0].Close()
	requests[0].Close()
	select {
	case <-wake:
	default:
		t.Fatal("cancelled head did not wake its successor")
	}
	replacement := b.NewCreditRequest(1000)
	if replacement == nil {
		t.Fatal("cancelled queue slot was not released")
	}
	defer replacement.Close()
	finish(Internet().SocketBytesMinute)
	if credit, _, _ := replacement.ReserveOrWait(); credit != nil {
		credit.Close()
		t.Fatal("replacement jumped ahead of existing owners")
	}
	for _, request := range requests[1:] {
		credit, _, _ := request.ReserveOrWait()
		if credit == nil {
			t.Fatal("cancellation lost the next owner")
		}
		credit.Close()
	}
	credit, _, _ := replacement.ReserveOrWait()
	if credit == nil {
		t.Fatal("replacement never reached the head")
	}
	credit.Close()
	if snapshot := b.Snapshot(); snapshot.WaitingExchanges != 0 || snapshot.PendingBytes != 0 {
		t.Fatal("retired requests retained queue slots or byte ownership", snapshot)
	}
}

func TestTrafficRequestUsesOriginalCompletedWindowAndCannotRefundFundedIO(t *testing.T) {
	b := NewTrafficBudget()
	finish, _ := b.Reserve(Internet().SocketBytesMinute)
	finish(0)
	first, second := b.NewCreditRequest(1000), b.NewCreditRequest(1)
	defer first.Close()
	defer second.Close()
	credit, wake, due := first.ReserveOrWait()
	if credit != nil || wake == nil || time.Until(due) < 59*time.Second {
		t.Fatal("request bypassed completed-byte window", due)
	}
	if credit, wake, due := second.ReserveOrWait(); credit != nil || wake == nil || !due.IsZero() {
		t.Fatal("non-head request armed independent refill/admission")
	}
	first.Close()
	b.mu.Lock()
	b.advance(b.latest + Internet().TrafficWindowSeconds)
	b.mu.Unlock()
	credit, _, _ = second.ReserveOrWait()
	if credit == nil {
		t.Fatal("new head failed after original window expired")
	}
	complete, ok := credit.Take(1)
	if !ok {
		t.Fatal("funded byte refused")
	}
	second.Close()
	credit.Close()
	if b.Snapshot().PendingBytes != 1 {
		t.Fatal("retiring request released native pending I/O")
	}
	complete(0)
	if snapshot := b.Snapshot(); snapshot.PendingBytes != 0 || snapshot.PayloadBytes != 1 {
		t.Fatal("native completion was lost or charged twice", snapshot)
	}
}

func TestTrafficRequestAdmissionAndCancellationAreConcurrentSafe(t *testing.T) {
	b := NewTrafficBudget()
	var workers sync.WaitGroup
	for range 64 {
		workers.Go(func() {
			for range 16 {
				request := b.NewCreditRequest(100)
				if request == nil {
					continue
				}
				credit, _, _ := request.ReserveOrWait()
				request.Close()
				request.Close()
				if credit != nil {
					credit.Close()
				}
				if snapshot := b.Snapshot(); snapshot.WaitingExchanges > Internet().InternetConnections || snapshot.PendingBytes < 0 {
					t.Error("concurrent request escaped bounded accounting", snapshot)
				}
			}
		})
	}
	workers.Wait()
	if snapshot := b.Snapshot(); snapshot.WaitingExchanges != 0 || snapshot.PendingBytes != 0 || snapshot.PayloadBytes != 0 {
		t.Fatal("concurrent requests leaked admission", snapshot)
	}
}
