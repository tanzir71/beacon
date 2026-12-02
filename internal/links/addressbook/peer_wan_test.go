package addressbook

import (
	"errors"
	"fmt"
	"net/netip"
	"testing"
	"time"
)

func TestWANPeerWaitingForStoreSpendsNoDestination(t *testing.T) {
	book, remote := offlineTestBook(t, testIdentity(t)), testIdentity(t)
	receipt := sourceReceipt(t, book, signedRecord(t, remote, testRecord(remote, recordTime)), recordTime)
	lifetime := &sourceEntryContext{Context: t.Context(), entered: make(chan struct{})}
	now := recordTime.Add(9900 * time.Millisecond)
	done := make(chan error, 1)
	book.mu.Lock()
	go func() {
		_, cancel, err := receipt.AuthorizeWANAddressFor(t.Context(), lifetime, "/ip4/192.168.1.8/tcp/4001", now)
		if cancel != nil {
			cancel()
		}
		done <- err
	}()
	<-lifetime.entered
	time.Sleep(150 * time.Millisecond)
	book.mu.Unlock()
	if err := <-done; err == nil {
		t.Fatal("expired admission was accepted")
	}
	if state, err := book.WANBudget(t.Context(), now); err != nil || state.AdmittedHour != 0 {
		t.Fatal("expired admission spent the WAN quota", state, err)
	}
}

func TestWANPeerAndInternetSourcesShareDestinationBudget(t *testing.T) {
	book, _, internet := internetDNSFixture(t)
	if _, err := book.GrantInternetDestination(t.Context(), internet, netip.MustParseAddr("203.0.113.1"), recordTime); err != nil {
		t.Fatal(err)
	}
	for index := 2; index <= 21; index++ {
		remote := testIdentity(t)
		record := testRecord(remote, recordTime)
		address := fmt.Sprintf("/ip4/203.0.113.%d/tcp/443", index)
		record.Addresses = []string{address + "/p2p/" + record.PeerID}
		receipt := sourceReceipt(t, book, signedRecord(t, remote, record), recordTime)
		lease, cancel, err := receipt.AuthorizeWANAddressFor(t.Context(), t.Context(), address, recordTime)
		if index == 21 {
			if !errors.Is(err, ErrInternetBudget) || lease != nil {
				t.Fatal("peer source escaped the shared twenty-destination limit", err)
			}
			continue
		}
		if err != nil || lease.Err() != nil {
			t.Fatal("signed peer destination was not admitted", index, err)
		}
		cancel()
	}
	if state, err := book.WANBudget(t.Context(), recordTime); err != nil || state.AdmittedHour != 20 || state.AdmittedDay != 20 {
		t.Fatal("peer and WSS counters diverged", state, err)
	}
}

func TestWANPeerOnlyBudgetSurvivesRestartAndSharesAddressClaims(t *testing.T) {
	book, remote := offlineTestBook(t, testIdentity(t)), testIdentity(t)
	path, owner := book.pathForOfflineTest(t), book.id
	record := testRecord(remote, recordTime)
	tcp, quic := "/ip4/203.0.113.44/tcp/443", "/ip4/203.0.113.44/udp/443/quic-v1"
	record.Addresses = []string{tcp + "/p2p/" + record.PeerID, quic + "/p2p/" + record.PeerID}
	receipt := sourceReceipt(t, book, signedRecord(t, remote, record), recordTime)
	copyReceipt := *receipt
	lease, cancel, err := receipt.AuthorizeWANAddressFor(t.Context(), t.Context(), tcp, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()
	if _, cancel, err := copyReceipt.AuthorizeAddressFor(t.Context(), t.Context(), tcp, recordTime); err == nil {
		cancel()
		t.Fatal("WAN source claim was reusable through the LAN source API")
	}
	other, stopOther, err := copyReceipt.AuthorizeWANAddressFor(t.Context(), t.Context(), quic, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	defer stopOther()
	if state, err := book.WANBudget(t.Context(), recordTime); err != nil || state.AdmittedHour != 1 || state.AdmittedDay != 1 {
		t.Fatal("transport or port bought another distinct destination", state, err)
	}
	if err := book.Close(); err != nil {
		t.Fatal(err)
	}
	awaitSourceCancellation(lease, t)
	awaitSourceCancellation(other, t)
	assertEncryptedFiles(t, path, "203.0.113.44", "peer_history")
	reopened, err := Open(t.Context(), path, owner)
	if err != nil {
		t.Fatal("peer-only WAN history could not reopen", err)
	}
	defer func() { _ = reopened.Close() }()
	if state, err := reopened.WANBudget(t.Context(), recordTime); err != nil || state.AdmittedHour != 1 || state.AdmittedDay != 1 {
		t.Fatal("restart reset peer WAN history", state, err)
	}
}

func TestWANPeerSourceRefusesUnsignedDNSLoopbackAndMalformedAddresses(t *testing.T) {
	book, remote := offlineTestBook(t, testIdentity(t)), testIdentity(t)
	record := testRecord(remote, recordTime)
	record.Addresses = []string{
		"/dns4/approved.invalid/tcp/443/p2p/" + record.PeerID,
		"/ip4/127.0.0.1/tcp/443/p2p/" + record.PeerID,
		"/ip4/203.0.113.45/tcp/443/p2p/" + record.PeerID,
	}
	receipt := sourceReceipt(t, book, signedRecord(t, remote, record), recordTime)
	for _, address := range []string{
		"/dns4/approved.invalid/tcp/443", "/ip4/127.0.0.1/tcp/443",
		"/ip4/203.0.113.46/tcp/443", "/ip4/203.0.113.45/tcp/0",
		"/ip4/203.0.113.45/udp/443", "/ip6/::ffff:203.0.113.45/tcp/443",
	} {
		if _, cancel, err := receipt.AuthorizeWANAddressFor(t.Context(), t.Context(), address, recordTime); err == nil {
			cancel()
			t.Fatal("unsafe or unsigned source was admitted", address)
		}
	}
	if state, err := book.WANBudget(t.Context(), recordTime); err != nil || state.AdmittedHour != 0 {
		t.Fatal("refused addresses spent the WAN budget", state, err)
	}
}
