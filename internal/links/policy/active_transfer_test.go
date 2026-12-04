package policy

import "testing"

func TestRelayTransferIsFiniteAndRetainsActualPendingIOSmoke(t *testing.T) {
	budget := NewTrafficBudget()
	for _, size := range []int64{0, RelayTransfers().BytesPerDirection + 1} {
		if _, ok := budget.NewRelayTransfer(size); ok {
			t.Fatal("invalid circuit cap admitted", size)
		}
	}
	owner, ok := budget.NewRelayTransfer(1)
	if !ok {
		t.Fatal("admitted endpoint not funded")
	}
	defer owner.Close()
	finish, ok := owner.TakeNative(65535)
	if !ok {
		t.Fatal("finite circuit overhead missing")
	}
	finish(0)
	last, ok := owner.TakeNative(5)
	if !ok {
		t.Fatal("exact final forwarding bytes missing")
	}
	if _, ok := owner.TakeNative(1); ok {
		t.Fatal("circuit borrowed ordinary bytes after exhaustion")
	}
	owner.Close()
	if state := budget.Snapshot(); state.RelayTransfers != 1 || state.ActivePendingBytes != 5 || state.SiteTransfers != 0 || state.FileTransfers != 0 || state.RuntimeTransfers != 0 || state.PayloadBytes != 0 {
		t.Fatal("closed circuit lost its pending owner", state)
	}
	last(0)
	last(0)
	if state := budget.Snapshot(); state.ActiveTransfers != 0 || state.ActivePendingBytes != 0 || state.ActivePayloadBytes != 65540 {
		t.Fatal("forwarding settlement leaked/doubled", state)
	}
}

func TestFileTransferUsesExactFiniteObjectBoundSmoke(t *testing.T) {
	budget := NewTrafficBudget()
	for _, size := range []int64{-1, 0, FileTransfers().ResponseBytes + 1} {
		if _, ok := budget.NewFileTransfer(size); ok {
			t.Fatal("invalid file size funded", size)
		}
	}
	file, ok := budget.NewFileTransfer(1)
	if !ok {
		t.Fatal("explicit object not funded")
	}
	defer file.Close()
	finish, ok := file.TakeNative(65535)
	if !ok {
		t.Fatal("bounded raw overhead unavailable")
	}
	finish(0)
	last, ok := file.TakeNative(5)
	if !ok {
		t.Fatal("exact final wire bytes unavailable")
	}
	if _, ok := file.TakeNative(1); ok {
		t.Fatal("file cap borrowed site/idle bytes")
	}
	file.Close()
	if snapshot := budget.Snapshot(); snapshot.FileTransfers != 1 || snapshot.ActivePendingBytes != 5 || snapshot.PayloadBytes != 0 || snapshot.SiteTransfers != 0 {
		t.Fatal("closed file lost pending owner", snapshot)
	}
	last(0)
	last(0)
	if snapshot := budget.Snapshot(); snapshot.ActiveTransfers != 0 || snapshot.ActivePendingBytes != 0 || snapshot.ActivePayloadBytes != 65540 {
		t.Fatal("file settlement leaked or doubled", snapshot)
	}
}

func TestSiteTransferRetainsPendingWithoutTakingRuntimeSlotsSmoke(t *testing.T) {
	budget := NewTrafficBudget()
	var resources []*ActiveTransfer
	for range ResourceHTTP().ActiveTransfers {
		owner, ok := budget.NewActiveTransfer(1)
		if !ok {
			t.Fatal("runtime admission unavailable")
		}
		defer owner.Close()
		resources = append(resources, owner)
	}
	site, ok := budget.NewSiteTransfer()
	if !ok {
		t.Fatal("runtime owners starved granted site")
	}
	defer site.Close()
	finish, ok := site.TakeNative(1400)
	if !ok {
		t.Fatal("native datagram not funded")
	}
	site.Close()
	if snapshot := budget.Snapshot(); snapshot.RuntimeTransfers != 4 || snapshot.SiteTransfers != 1 || snapshot.ActiveTransfers != 5 || snapshot.ActivePendingBytes != 1400 || snapshot.PendingBytes != 0 {
		t.Fatal("native pending ownership disappeared", snapshot)
	}
	if _, ok := site.TakeNative(1); ok {
		t.Fatal("closed native owner acquired more bytes")
	}
	if _, ok := resources[0].TakeNative(1); ok {
		t.Fatal("runtime owner became a native grant")
	}
	finish(1400)
	finish(1400)
	if snapshot := budget.Snapshot(); snapshot.SiteTransfers != 0 || snapshot.ActivePendingBytes != 0 || snapshot.RuntimeTransfers != 4 {
		t.Fatal("native settlement leaked or took runtime slots", snapshot)
	}
}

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
