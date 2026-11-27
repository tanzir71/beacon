package events

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/bundle"
	"github.com/tanzir71/beacon/internal/identity"
)

func offlineProofFixture(t *testing.T) (*Service, *Service, *identity.Identity, []byte, func()) {
	t.Helper()
	a, b := newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "a.db")})
	r := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	start(t, s)
	stopR := start(t, r)
	if _, err := s.Send(t.Context(), b.NostrPublicKey().Hex(), "Only this recipient can prove terminal consumption"); err != nil {
		t.Fatal(err)
	}
	for index, pair := range [][2]*Service{{s, r}, {r, s}, {s, r}} {
		if _, err := pair[1].ImportOffline(t.Context(), offlineTestID(index+80), offlinePackets(t, pair[0], 1)); err != nil {
			t.Fatal(err)
		}
	}
	proofs, err := r.ExportOfflineProofs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return s, r, b, proofs, stopR
}

func TestOfflineProofsRejectForgeryWrongBindingsAndMalformedSetsAtomically(t *testing.T) {
	s, _, recipient, wire, _ := offlineProofFixture(t)
	var original offlineProofSet
	if err := json.Unmarshal(wire, &original); err != nil || len(original.Proofs) != 1 {
		t.Fatal(err)
	}
	other := newIdentity(t)
	before := offlineQueueState(t, s)
	for _, attack := range []string{"signature", "author", "message", "lane", "domain", "content", "tags"} {
		t.Run(attack, func(t *testing.T) {
			var event nostr.Event
			if err := json.Unmarshal(original.Proofs[0], &event); err != nil {
				t.Fatal(err)
			}
			signer := recipient
			switch attack {
			case "author":
				signer = other
			case "message":
				event.Tags[3][1] = offlineTestID(999)
			case "lane":
				event.Tags[4][1] = string(PathInternet)
			case "domain":
				event.Tags[0][1] += "-wrong"
			case "content":
				event.Content = "not an exact terminal proof"
			case "tags":
				event.Tags = append(event.Tags, event.Tags[1])
			}
			if err := signer.Signer().SignEvent(t.Context(), &event); err != nil {
				t.Fatal(err)
			}
			if attack == "signature" {
				event.Sig[0] ^= 1
			}
			set := offlineProofSet{Version: 1, Proofs: []json.RawMessage{[]byte(event.String())}}
			if attack == "message" {
				// Both signatures are valid. A valid selected proof plus a second
				// misbound proof must still roll back every queue update.
				set.Proofs = append(set.Proofs, original.Proofs[0])
				sort.Slice(set.Proofs, func(i, j int) bool {
					var a, b nostr.Event
					_ = json.Unmarshal(set.Proofs[i], &a)
					_ = json.Unmarshal(set.Proofs[j], &b)
					return a.ID.Hex() < b.ID.Hex()
				})
			}
			data, err := json.Marshal(set)
			if err != nil {
				t.Fatal(err)
			}
			if count, err := s.ApplyOfflineProofs(t.Context(), data); err == nil || count != 0 || before != offlineQueueState(t, s) {
				t.Fatal("forged/misbound proof changed pending work", count, err)
			}
		})
	}
	for _, data := range [][]byte{[]byte(`{"version":1,"proofs":null}`), []byte(`{"version":1,"version":1,"proofs":[]}`), []byte(`{"version":1,"proofs":[],"extra":1}`), bytes.Repeat([]byte("x"), MaxOfflineProofData+1)} {
		if count, err := s.ApplyOfflineProofs(t.Context(), data); err == nil || count != 0 || before != offlineQueueState(t, s) {
			t.Fatal("malformed proof set changed pending work", count, err)
		}
	}
	if count, err := s.ApplyOfflineProofs(t.Context(), wire); err != nil || count != 1 {
		t.Fatal("refusals poisoned later valid consumption", count, err)
	}
}

func TestOfflineProofMaximumFramingFitsOriginalArchiveFileLimit(t *testing.T) {
	id := newIdentity(t)
	event := nostr.Event{Kind: 30078, CreatedAt: nostr.Timestamp(math.MaxInt64), Content: "", Tags: nostr.Tags{
		{"d", offlineProofDomain}, {"e", offlineTestID(1)}, {"p", offlineTestID(2)}, {"m", offlineTestID(3)}, {"k", string(PathInternetMailbox)},
	}}
	if err := id.Signer().SignEvent(t.Context(), &event); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(event)
	if err != nil || len(data) > MaxOfflineProofBytes || MaxOfflineProofData > bundle.MaxFileBytes {
		t.Fatal("derived maximum exceeds an original file ceiling", len(data), MaxOfflineProofData, err)
	}
	if _, err := parseOfflineProof(data, func(event nostr.Event) bool { return event.VerifySignature() }); err != nil {
		t.Fatal("largest timestamp/lane SDK proof failed", err)
	}
	t.Logf("closed proof maximum fixture: %d bytes; whole retained proof ceiling %d bytes", len(data), MaxOfflineProofData)
}

func TestOfflineImportSkipsOtherRecipientsAndCancellationJoinsItsInvocation(t *testing.T) {
	a, b, c := newIdentity(t), newIdentity(t), newIdentity(t)
	r := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	if _, err := r.ImportOffline(t.Context(), offlineTestID(20), nil); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	stop := start(t, r)
	foreign := prepare(t, a, c, "must stay opaque to this node")
	if result, err := r.ImportOffline(t.Context(), offlineTestID(20), [][]byte{foreign}); err != nil || result.Skipped != 1 || result.Processed != 0 || !result.Completed || len(messages(t, r, a)) != 0 {
		t.Fatal("foreign recipient was decrypted/applied", result, err)
	}
	packet := prepare(t, a, b, "selected packet")
	var bad nostr.Event
	if err := json.Unmarshal(packet, &bad); err != nil {
		t.Fatal(err)
	}
	bad.Sig[0] ^= 1
	before := offlineQueueState(t, r)
	if _, err := r.ImportOffline(t.Context(), offlineTestID(21), [][]byte{foreign, []byte(bad.String())}); err == nil || before != offlineQueueState(t, r) {
		t.Fatal("invalid tail changed store", err)
	}
	if _, err := r.ImportOffline(t.Context(), offlineTestID(22), make([][]byte, MaxOfflinePackets+1)); err == nil {
		t.Fatal("oversized packet set accepted")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := r.ImportOffline(ctx, offlineTestID(23), [][]byte{packet}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	scope := r.active
	scope.offline <- struct{}{} // Occupy the current invocation's manual owner.
	done := make(chan error, 1)
	go func() { _, err := r.ImportOffline(t.Context(), offlineTestID(23), [][]byte{packet}); done <- err }()
	eventually(t, func() bool { return len(scope.slots) == 1 })
	stopped := make(chan struct{})
	go func() { stop(); close(stopped) }()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("retiring invocation did not cancel waiting manual work")
	}
	<-scope.offline
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not join manual operation")
	}
	start(t, r)
	if result, err := r.ImportOffline(t.Context(), offlineTestID(23), [][]byte{packet}); err != nil || !result.Completed || result.Processed != 1 {
		t.Fatal("cancelled work escaped into or poisoned replacement Run", result, err)
	}
}

func TestOfflineCheckpointCapacityRollsBackMessageAndReturn(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	r := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	start(t, r)
	tx, err := r.active.db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	// Authenticate bounded history records without inventing 10,000 delivered
	// messages. This is a storage admission fixture, not full-file acceptance.
	for index := range MaxMessages {
		value := offlineProgress{Marker: offlineImportMarker, ID: offlineTestID(index + 1000), Digest: offlineTestID(1), Total: 1, Next: 1}
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		encrypted, err := b.Signer().Encrypt(t.Context(), string(data), b.NostrPublicKey())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(t.Context(), "INSERT INTO offline_imports(id,record) VALUES(?,?)", value.ID, encrypted); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	packet := prepare(t, a, b, "No acknowledgement or message without an atomic checkpoint")
	if result, err := r.ImportOffline(t.Context(), offlineTestID(MaxMessages+2000), [][]byte{packet}); !errors.Is(err, ErrBusy) || result.Next != 0 || result.Completed || len(messages(t, r, a)) != 0 {
		t.Fatal("history capacity committed an uncheckpointed prefix", result, err)
	}
	offlinePackets(t, r, 0)
}

func TestOfflinePersistedProgressAndPassiveProofCorruptionFailClosed(t *testing.T) {
	t.Run("progress", func(t *testing.T) {
		a, b := newIdentity(t), newIdentity(t)
		r := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
		stop := start(t, r)
		if _, err := r.ImportOffline(t.Context(), offlineTestID(30), [][]byte{prepare(t, a, b, "authenticated checkpoint")}); err != nil {
			t.Fatal(err)
		}
		if _, err := r.active.db.ExecContext(t.Context(), "UPDATE offline_imports SET record='invalid'"); err != nil {
			t.Fatal(err)
		}
		stop()
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		if err := r.Run(ctx); !errors.Is(err, ErrStore) || r.Ready() {
			t.Fatal("corrupt progress was adopted by replacement Run", err)
		}
	})
	t.Run("passive proof", func(t *testing.T) {
		_, r, _, _, stop := offlineProofFixture(t)
		tx, err := r.active.db.BeginTx(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		var id string
		if err := tx.QueryRowContext(t.Context(), "SELECT id FROM receipt_outbox LIMIT 1").Scan(&id); err != nil {
			t.Fatal(err)
		}
		value, err := r.readReceiptOutbox(t.Context(), tx, id)
		if err != nil {
			t.Fatal(err)
		}
		var proof nostr.Event
		if err := json.Unmarshal(value.Returns[0].OfflineProof, &proof); err != nil {
			t.Fatal(err)
		}
		proof.Sig[0] ^= 1
		value.Returns[0].OfflineProof = []byte(proof.String())
		if err := r.writeReceiptOutbox(t.Context(), tx, value); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		if data, err := r.ExportOfflineProofs(t.Context()); err == nil || data != nil {
			t.Fatal("bad stored proof escaped into a private export", err)
		}
		stop()
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		if err := r.Run(ctx); !errors.Is(err, ErrStore) || r.Ready() {
			t.Fatal("replacement Run adopted a corrupt passive proof", err)
		}
	})
}

func TestOfflineArrivalRetainsFourLaneCeilingAndFifthReceiptCannotPoisonStore(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	s := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "a.db")})
	r := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	start(t, s)
	start(t, r)
	if _, err := s.Send(t.Context(), b.NostrPublicKey().Hex(), "Five arrivals still retain only four lane receipts"); err != nil {
		t.Fatal(err)
	}
	packet := offlinePackets(t, s, 1)[0]
	for _, kind := range []PathKind{PathBeacon, PathBeaconMailbox, PathInternet, PathInternetMailbox} {
		if _, err := r.ReceiveVia(t.Context(), kind, packet); err != nil {
			t.Fatal(err)
		}
	}
	before := offlineQueueState(t, r)
	if _, err := r.ImportOffline(t.Context(), offlineTestID(31), [][]byte{packet}); err != nil || before != offlineQueueState(t, r) {
		t.Fatal("fifth actual arrival expanded or rewrote retained evidence", err)
	}
	for _, receipt := range offlinePackets(t, r, MaxDeliveryPaths) {
		if err := s.ReceiveWrapped(t.Context(), receipt); err != nil {
			t.Fatal(err)
		}
	}
	var wrap nostr.Event
	if err := json.Unmarshal(packet, &wrap); err != nil {
		t.Fatal(err)
	}
	rumor, err := r.unwrap(t.Context(), wrap)
	if err != nil {
		t.Fatal(err)
	}
	fifth, err := r.prepareReceipt(t.Context(), rumor, PathBundle)
	if err != nil {
		t.Fatal(err)
	}
	before = offlineQueueState(t, s)
	if err := s.ReceiveWrapped(t.Context(), fifth); err == nil || before != offlineQueueState(t, s) {
		t.Fatal("validly signed fifth receipt poisoned bounded sender evidence", err)
	}
	if got := messages(t, s, b); len(got) != 1 || len(got[0].Receipts) != MaxDeliveryPaths || got[0].Status != "delivered" {
		t.Fatal("bounded sender store no longer authenticates", got)
	}
}
