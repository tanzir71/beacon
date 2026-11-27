package app

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"reflect"
	"runtime/pprof"
	"sync"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/bundle"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/identity"
)

type offlineIntegrationNode struct {
	*events.Service
	id   *identity.Identity
	path string
}

func newOfflineIntegrationNode(t *testing.T) offlineIntegrationNode {
	t.Helper()
	directory := t.TempDir()
	id, err := identity.Open(filepath.Join(directory, "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "events.db")
	return offlineIntegrationNode{events.NewService(events.Options{Identity: id, DatabasePath: path}), id, path}
}

func startOfflineIntegrationNode(t *testing.T, node offlineIntegrationNode) func() {
	t.Helper()
	return startOfflineIntegrationNodeWithin(t, node, 5*time.Second)
}

func startOfflineIntegrationNodeWithin(t *testing.T, node offlineIntegrationNode, readiness time.Duration) func() {
	t.Helper()
	started := time.Now()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- node.Run(ctx) }()
	var once sync.Once
	stop := func() {
		once.Do(func() {
			cancel()
			select {
			case err := <-done:
				if err != nil {
					t.Error(err)
				}
			case <-time.After(5 * time.Second):
				t.Error("offline integration owner did not join")
			}
		})
	}
	t.Cleanup(stop)
	deadline := time.Now().Add(readiness)
	for !node.Ready() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !node.Ready() {
		select {
		case err := <-done:
			done <- err // Cleanup still owns the join/result.
			t.Logf("offline integration Run already returned: %v", err)
		default:
			var stacks bytes.Buffer
			// Debug level one prints function names/locations, never argument
			// values or local message/key/passphrase data.
			if err := pprof.Lookup("goroutine").WriteTo(&stacks, 1); err == nil {
				t.Log(stacks.String())
			}
		}
		t.Fatal("offline integration owner did not become ready")
	}
	t.Logf("offline integration owner ready in %s", time.Since(started))
	return stop
}

func offlineIntegrationPackets(t *testing.T, node offlineIntegrationNode, count int) [][]byte {
	t.Helper()
	packets, err := node.OfflineEvents(t.Context())
	if err != nil || len(packets) != count {
		t.Fatal("wrong complete pending snapshot", len(packets), count, err)
	}
	return packets
}

func offlineIntegrationImport(t *testing.T, node offlineIntegrationNode, index, count int, packets [][]byte) {
	t.Helper()
	result, err := node.ImportOffline(t.Context(), fmt.Sprintf("%064x", index), packets)
	if err != nil || !result.Completed || result.Processed != count || result.Next != len(packets) {
		t.Fatal("incomplete authenticated handover", result, err)
	}
}

func offlineIntegrationProofs(t *testing.T, from, to offlineIntegrationNode, count int) {
	t.Helper()
	proofs, err := from.ExportOfflineProofs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got, err := to.ApplyOfflineProofs(t.Context(), proofs); err != nil || got != count {
		t.Fatal("wrong exact terminal retirement", got, count, err)
	}
}

func TestOfflineMessagesAndProofsCrossRealEncryptedArchives(t *testing.T) {
	s, r := newOfflineIntegrationNode(t), newOfflineIntegrationNode(t)
	startOfflineIntegrationNode(t, s)
	startOfflineIntegrationNode(t, r)
	if _, err := s.Send(t.Context(), r.id.NostrPublicKey().Hex(), "isolated nodes, encrypted files, genuine return proof"); err != nil {
		t.Fatal(err)
	}
	for index := range 4 {
		from, to := s, r
		if index%2 == 1 {
			from, to = r, s
		}
		packets, err := from.OfflineEvents(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		proofs, err := from.ExportOfflineProofs(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(t.TempDir(), "usb.beacon")
		const passphrase = "a real offline handover passphrase" // #nosec G101 -- Public deterministic fixture value, never an installation credential.
		if err := bundle.ExportEncrypted(t.Context(), file, from.id, bundle.Content{CiphertextEvents: packets, ControlProofs: proofs}, passphrase); err != nil {
			t.Fatal(err)
		}
		imported, err := bundle.ImportEncrypted(t.Context(), file, filepath.Join(t.TempDir(), "cache"), passphrase)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := to.ApplyOfflineProofs(t.Context(), imported.ControlProofs); err != nil {
			t.Fatal(err)
		}
		if _, err := to.ImportOffline(t.Context(), imported.BundleID, imported.CiphertextEvents); err != nil {
			t.Fatal(err)
		}
		if _, err := to.ApplyOfflineProofs(t.Context(), imported.ControlProofs); err != nil {
			t.Fatal(err)
		}
	}
	offlineIntegrationPackets(t, s, 0)
	offlineIntegrationPackets(t, r, 0)
	got, err := s.Messages(t.Context(), r.id.NostrPublicKey().Hex())
	incoming, incomingErr := r.Messages(t.Context(), s.id.NostrPublicKey().Hex())
	if err != nil || incomingErr != nil || len(got) != 1 || got[0].FirstPath != events.PathBundle || got[0].Status != "delivered" || len(incoming) != 1 {
		t.Fatal("encrypted handover did not complete exactly once", got, err, incomingErr)
	}
}

func TestOfflineMaximumExchangeFreesFullQueuesAndRetiresEveryReturn(t *testing.T) {
	s, r := newOfflineIntegrationNode(t), newOfflineIntegrationNode(t)
	stopS := startOfflineIntegrationNode(t, s)
	startOfflineIntegrationNode(t, r)
	const marker = "private maximum isolated handover 82237"
	send := func(from, to offlineIntegrationNode, family string) {
		t.Helper()
		for index := range events.MaxQueued {
			if _, err := from.Send(t.Context(), to.id.NostrPublicKey().Hex(), fmt.Sprintf("%s %s %d", marker, family, index)); err != nil {
				t.Fatal(index, err)
			}
		}
	}
	send(s, r, "first")
	public, err := s.WrappedEvents(t.Context())
	if err != nil || len(public) != events.QueryLimit || events.QueryLimit >= events.MaxQueued {
		t.Fatal("public query ceased to be a truncated view", len(public), err)
	}
	offlineIntegrationImport(t, r, 101, events.MaxQueued, offlineIntegrationPackets(t, s, events.MaxQueued))
	offlineIntegrationImport(t, s, 102, events.MaxQueued, offlineIntegrationPackets(t, r, events.MaxQueued))
	send(r, s, "opposite")
	// The full file includes previously consumed receipt packets too. Their
	// exact pending terminal packets must be reused, never charged a second slot.
	offlineIntegrationImport(t, s, 103, 2*events.MaxQueued, offlineIntegrationPackets(t, r, 2*events.MaxQueued))
	send(s, r, "new")
	all := offlineIntegrationPackets(t, s, 3*events.MaxQueued)
	for _, packet := range all {
		if bytes.Contains(packet, []byte(marker)) {
			t.Fatal("private body escaped into a forwarding file")
		}
	}
	if !reflect.DeepEqual(all, offlineIntegrationPackets(t, s, 3*events.MaxQueued)) {
		t.Fatal("snapshot changed pending ciphertext")
	}
	stopS()
	// Match the existing genuine full-store authentication fixture's test-owner
	// bound. This new integration check verifies all persisted messages/controls
	// before readiness; discovery/reconnection and shutdown keep their own bounds.
	startOfflineIntegrationNodeWithin(t, s, time.Minute)
	if !reflect.DeepEqual(all, offlineIntegrationPackets(t, s, 3*events.MaxQueued)) {
		t.Fatal("restart changed pending transfer ownership")
	}
	// R starts with all 256 ordinary returns still pending. The mixed file must
	// consume terminals first to free capacity before its 256 new originals.
	offlineIntegrationPackets(t, r, 2*events.MaxQueued)
	offlineIntegrationImport(t, r, 104, 3*events.MaxQueued, all)
	offlineIntegrationProofs(t, r, s, events.MaxQueued)
	offlineIntegrationImport(t, s, 105, 2*events.MaxQueued, offlineIntegrationPackets(t, r, 2*events.MaxQueued))
	offlineIntegrationProofs(t, s, r, events.MaxQueued)
	offlineIntegrationImport(t, r, 106, events.MaxQueued, offlineIntegrationPackets(t, s, events.MaxQueued))
	offlineIntegrationProofs(t, r, s, events.MaxQueued)
	for _, node := range []offlineIntegrationNode{s, r} {
		offlineIntegrationPackets(t, node, 0)
		// Independent read-only verification of the real owner's retained store,
		// beyond the intentionally 200-item public message projection.
		db, err := sql.Open("sqlite", node.path)
		if err != nil {
			t.Fatal(err)
		}
		var total, queued int
		err = db.QueryRowContext(t.Context(), "SELECT count(*),coalesce(sum(status='queued'),0) FROM messages").Scan(&total, &queued)
		if closeErr := db.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
		if err != nil || total != 3*events.MaxQueued || queued != 0 {
			t.Fatal("isolated exchange lost messages or left originals queued", total, queued, err)
		}
		pending, err := node.PendingReceipts(t.Context())
		terminal, terminalErr := node.PendingReceiptCompletions(t.Context())
		if err != nil || terminalErr != nil || len(pending) != 0 || len(terminal) != 0 {
			t.Fatal("completion left a return queue nonempty", err, terminalErr)
		}
	}
}
