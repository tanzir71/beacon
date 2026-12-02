package policy

import (
	"context"
	"testing"
)

func TestLighthouseCapacityIsOwnedAndIncludesTheExistingWSSSlots(t *testing.T) {
	budget := NewConnectionBudget()
	if budget.Limit() != MaxConnections {
		t.Fatal("ordinary default changed")
	}
	permission, cancel := context.WithCancel(t.Context())
	defer cancel()
	retire, ok := budget.AcquireLighthouse(permission)
	if !ok || budget.Limit() != LighthouseConnections {
		t.Fatal("explicit role owner did not acquire lighthouse capacity")
	}
	defer retire()
	if extra, ok := budget.AcquireLighthouse(permission); ok {
		extra()
		t.Fatal("overlapping role owners acquired the same capacity")
	}
	var sockets []func()
	defer func() {
		for _, closeSocket := range sockets {
			closeSocket()
		}
	}()
	for index := range LighthouseConnections {
		kind := PeerInternetConnection
		if index < 4 {
			kind = InternetConnection
		}
		closeSocket, admitted := budget.Acquire(kind)
		if !admitted {
			t.Fatal("declared lighthouse capacity unavailable", index)
		}
		sockets = append(sockets, closeSocket)
	}
	if closeSocket, admitted := budget.Acquire(LANConnection); admitted {
		closeSocket()
		t.Fatal("513th socket escaped the shared ceiling")
	}
	if got := budget.Snapshot(); got.Total != 512 || got.Internet != 4 || got.PeerInternet != 508 {
		t.Fatal("lighthouse and WSS owners used independent ordinary pools", got)
	}
	// Revocation cannot release native ownership early or lend the former role's
	// larger admission ceiling to ordinary work while cleanup is still pending.
	cancel()
	for index := 0; index < 4; index++ {
		sockets[index]()
	}
	if budget.Limit() != LighthouseConnections || budget.Snapshot().Total != 508 {
		t.Fatal("revocation prematurely released draining socket ownership")
	}
	if closeSocket, admitted := budget.Acquire(InternetConnection); admitted {
		closeSocket()
		t.Fatal("revoked lighthouse permission admitted new ordinary work above 32")
	}
	for _, closeSocket := range sockets {
		closeSocket()
	}
	retire()
	retire()
	if budget.Limit() != MaxConnections || budget.Snapshot().Total != 0 {
		t.Fatal("joined role retirement changed ordinary ownership")
	}
	for range MaxConnections {
		closeSocket, admitted := budget.Acquire(PeerInternetConnection)
		if !admitted {
			t.Fatal("ordinary capacity was not restored")
		}
		sockets = append(sockets, closeSocket)
	}
	if closeSocket, admitted := budget.Acquire(PeerInternetConnection); admitted {
		closeSocket()
		t.Fatal("retired lighthouse capacity survived into ordinary mode")
	}
}
