package policy

import "testing"

func TestExplicitTransferKeepsIdleAdmissionAndPendingOwnershipSmoke(t *testing.T) {
	budget := NewTrafficBudget()
	if transfer, ok := budget.NewActiveTransfer(0); ok || transfer != nil {
		t.Fatal("unbounded active transfer admitted")
	}
	transfer, ok := budget.NewActiveTransfer(128 << 10)
	if !ok {
		t.Fatal("finite explicit transfer refused")
	}
	for remaining := 128 << 10; remaining > 0; {
		size := min(remaining, Internet().SocketChunkBytes)
		finish, ok := transfer.Take(size)
		if !ok {
			t.Fatal("explicit payload incorrectly spent idle allowance")
		}
		finish(0)
		remaining -= size
	}
	if snapshot := budget.Snapshot(); snapshot.PayloadBytes != 0 || snapshot.ActivePayloadBytes != 128<<10 || snapshot.ActiveTransfers != 1 {
		t.Fatal("active traffic disappeared or borrowed idle bytes", snapshot)
	}
	finish, ok := budget.Reserve(Internet().SocketBytesMinute)
	if !ok {
		t.Fatal("explicit transfer exhausted idle allowance")
	}
	if _, ok := budget.Reserve(1); ok {
		t.Fatal("active owner widened ordinary allowance")
	}
	finish(Internet().SocketBytesMinute)
	pending, ok := transfer.Take(1024)
	if !ok {
		t.Fatal("bounded protocol overhead refused")
	}
	transfer.Close()
	transfer.Close()
	if snapshot := budget.Snapshot(); snapshot.ActivePendingBytes != 1024 || snapshot.ActiveTransfers != 1 {
		t.Fatal("close released outstanding raw I/O early", snapshot)
	}
	if _, ok := transfer.Take(1); ok {
		t.Fatal("closed capability admitted more bytes")
	}
	pending(1024)
	pending(0)
	if snapshot := budget.Snapshot(); snapshot.ActivePendingBytes != 0 || snapshot.ActiveTransfers != 0 || snapshot.ActivePayloadBytes != 128<<10 {
		t.Fatal("settlement leaked or double charged active bytes", snapshot)
	}
	var transfers []*ActiveTransfer
	for range ResourceHTTP().ActiveTransfers {
		value, ok := budget.NewActiveTransfer(1)
		if !ok {
			t.Fatal("bounded transfer capacity refused")
		}
		transfers = append(transfers, value)
	}
	if _, ok := budget.NewActiveTransfer(1); ok {
		t.Fatal("active capacity exceeded")
	}
	for _, value := range transfers {
		value.Close()
	}
	finite, ok := budget.NewActiveTransfer(1)
	if !ok {
		t.Fatal("settled active capacity was not released")
	}
	for remaining := int64(1) + ResourceHTTP().OverheadBytes; remaining > 0; {
		size := int(min(remaining, int64(Internet().SocketChunkBytes)))
		finish, ok := finite.Take(size)
		if !ok {
			t.Fatal("finite allowance lost accounted bytes")
		}
		finish(0)
		remaining -= int64(size)
	}
	if _, ok := finite.Take(1); ok {
		t.Fatal("active transfer became an unlimited allowance")
	}
	finite.Close()
}
