package addressbook

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type sourceEntryContext struct {
	context.Context
	once    sync.Once
	entered chan struct{}
}

func TestCompletedDialObservationRetainsOnlyItsOriginalSource(t *testing.T) {
	b, remote := offlineTestBook(t, testIdentity(t)), testIdentity(t)
	record := testRecord(remote, recordTime)
	r := sourceReceipt(t, b, signedRecord(t, remote, record), recordTime)
	address := "/ip4/192.168.1.8/tcp/4001"
	lease, cancel, err := r.AuthorizeAddressFor(t.Context(), t.Context(), address, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()
	authority := DialObservationSource(lease)
	public, endpoint, expires := authority.Observation(time.Now())
	if public != remote.NostrPublicKey().Hex() || endpoint != address || expires.IsZero() || DialObservationSource(t.Context()) != nil {
		t.Fatal("source identity was unsealed or changed", public, endpoint, expires)
	}
	cancel()
	if public, _, _ := authority.Observation(time.Now()); public == "" {
		t.Fatal("short attempt retirement erased its completed source fact")
	}
	if public, _, _ := authority.Observation(expires); public != "" {
		t.Fatal("observation source outlived its admitted expiry")
	}
	record.IssuedAt++
	record.ExpiresAt++
	if _, err := b.Import(t.Context(), signedRecord(t, remote, record), recordTime.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if public, _, _ := authority.Observation(time.Now()); public != "" {
		t.Fatal("superseded source retained observation authority")
	}
}

func (c *sourceEntryContext) Err() error {
	c.once.Do(func() { close(c.entered) })
	return c.Context.Err()
}

func TestDialSourceWaitingForStoreCannotExtendAdmissionOrExpiry(t *testing.T) {
	for _, action := range []string{"attempt", "expiry"} {
		t.Run(action, func(t *testing.T) {
			b, remote := offlineTestBook(t, testIdentity(t)), testIdentity(t)
			record := testRecord(remote, recordTime)
			now := recordTime.Add(9900 * time.Millisecond)
			if action == "expiry" {
				record.ExpiresAt = record.IssuedAt + 1
				now = recordTime.Add(900 * time.Millisecond)
			}
			r := sourceReceipt(t, b, signedRecord(t, remote, record), recordTime)
			lifetime := &sourceEntryContext{Context: t.Context(), entered: make(chan struct{})}
			done := make(chan error, 1)
			b.mu.Lock()
			go func() {
				_, cancel, err := r.AuthorizeAddressFor(t.Context(), lifetime, "/ip4/192.168.1.8/tcp/4001", now)
				if cancel != nil {
					cancel()
				}
				done <- err
			}()
			<-lifetime.entered
			// The API has entered, and its only remaining 100ms elapses while
			// a real book operation holds the lock. No source I/O is permitted.
			time.Sleep(150 * time.Millisecond)
			b.mu.Unlock()
			select {
			case err := <-done:
				if err == nil {
					t.Fatal("store wait extended source validity", action)
				}
			case <-time.After(time.Second):
				t.Fatal("source admission did not join after store release")
			}
		})
	}
}

func sourceReceipt(t *testing.T, b *Book, wire []byte, now time.Time) *DialReservation {
	t.Helper()
	if _, err := b.Import(t.Context(), wire, now); err != nil {
		t.Fatal(err)
	}
	r, err := b.ReserveDial(t.Context(), wire, now)
	if err != nil || !r.Granted() || !r.Consume(r.state.PublicKey, r.state.RecordID) {
		t.Fatal("source not reserved", err)
	}
	return r
}

func awaitSourceCancellation(lease context.Context, t *testing.T) {
	t.Helper()
	select {
	case <-lease.Done():
	case <-time.After(time.Second):
		t.Fatal("source was not revoked")
	}
}

func TestDialSourceClaimsExactAddressesOnceAcrossCopies(t *testing.T) {
	b, remote := offlineTestBook(t, testIdentity(t)), testIdentity(t)
	record := testRecord(remote, recordTime)
	first := "/ip4/192.168.1.8/tcp/4001"
	second := "/ip4/192.168.1.8/udp/4001/quic-v1"
	record.Addresses = []string{first + "/p2p/" + record.PeerID, second + "/p2p/" + record.PeerID}
	wire := signedRecord(t, remote, record)
	r := sourceReceipt(t, b, wire, recordTime)
	copyReceipt := *r
	if _, cancel, err := r.AuthorizeAddressFor(t.Context(), t.Context(), first+"/extra", recordTime); err == nil {
		cancel()
		t.Fatal("unsigned endpoint authorized")
	}
	op, release := context.WithCancel(t.Context())
	lease, cancel, err := r.AuthorizeAddressFor(op, t.Context(), first, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()
	release()
	if lease.Err() != nil {
		t.Fatal("short operation cancellation ended the connection lifetime")
	}
	if _, cancel, err := copyReceipt.AuthorizeAddressFor(t.Context(), t.Context(), first, recordTime); err == nil {
		cancel()
		t.Fatal("copied receipt reclaimed an address")
	}
	other, cancelOther, err := copyReceipt.AuthorizeAddressFor(t.Context(), t.Context(), second, recordTime)
	if err != nil || other.Err() != nil {
		t.Fatal("another signed transport address was refused", err)
	}
	defer cancelOther()
	if _, err := b.Import(t.Context(), wire, recordTime); err != nil || lease.Err() != nil {
		t.Fatal("record replay revoked current authority", err)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	awaitSourceCancellation(lease, t)
	awaitSourceCancellation(other, t)
	if _, cancel, err := r.AuthorizeAddressFor(t.Context(), t.Context(), second, recordTime); err == nil {
		cancel()
		t.Fatal("closed book revived a receipt")
	}
}

func TestDialSourceRejectsUnconsumedStaleSupersededAndReopenedReceipts(t *testing.T) {
	for _, action := range []string{"unconsumed", "stale", "refresh", "restart", "owner-stopped"} {
		t.Run(action, func(t *testing.T) {
			owner, remote := testIdentity(t), testIdentity(t)
			path := filepath.Join(t.TempDir(), "book.db")
			lifetime, stop := context.WithCancel(t.Context())
			defer stop()
			b, err := OpenFor(t.Context(), lifetime, path, owner)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = b.Close() })
			record := testRecord(remote, recordTime)
			wire := signedRecord(t, remote, record)
			if _, err := b.Import(t.Context(), wire, recordTime); err != nil {
				t.Fatal(err)
			}
			r, err := b.ReserveDial(t.Context(), wire, recordTime)
			if err != nil || !r.Granted() {
				t.Fatal(err)
			}
			if action != "unconsumed" && !r.Consume(r.state.PublicKey, r.state.RecordID) {
				t.Fatal("receipt not consumable")
			}
			now := recordTime
			switch action {
			case "stale":
				now = now.Add(10 * time.Second)
			case "refresh":
				record.IssuedAt++
				if _, err := b.Import(t.Context(), signedRecord(t, remote, record), recordTime); err != nil {
					t.Fatal(err)
				}
			case "restart":
				if err := b.Close(); err != nil {
					t.Fatal(err)
				}
				reopened, err := Open(t.Context(), path, owner)
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = reopened.Close() }()
			case "owner-stopped":
				stop()
			}
			if _, cancel, err := r.AuthorizeAddressFor(t.Context(), t.Context(), strings.TrimSuffix(record.Addresses[0], "/p2p/"+record.PeerID), now); err == nil {
				cancel()
				t.Fatal("invalid receipt authorized a socket")
			}
		})
	}
}

func TestDialSourceRefreshRevokesOnlyAfterAChangedCommit(t *testing.T) {
	for _, offline := range []bool{false, true} {
		t.Run(map[bool]string{false: "import", true: "offline-merge"}[offline], func(t *testing.T) {
			b, remote := offlineTestBook(t, testIdentity(t)), testIdentity(t)
			record := testRecord(remote, recordTime)
			wire := signedRecord(t, remote, record)
			r := sourceReceipt(t, b, wire, recordTime)
			lease, cancel, err := r.AuthorizeAddressFor(t.Context(), t.Context(), "/ip4/192.168.1.8/tcp/4001", recordTime)
			if err != nil {
				t.Fatal(err)
			}
			defer cancel()
			merge := func(wire []byte) error {
				if !offline {
					_, err := b.Import(t.Context(), wire, recordTime)
					return err
				}
				source := offlineTestBook(t, testIdentity(t))
				if _, err := source.Import(t.Context(), wire, recordTime); err != nil {
					return err
				}
				snapshot, err := source.ExportOffline(t.Context())
				if err != nil {
					return err
				}
				_, err = b.MergeOffline(t.Context(), snapshot, recordTime)
				return err
			}
			if err := merge(wire); err != nil || lease.Err() != nil {
				t.Fatal("identical source revoked the live connection", err)
			}
			older := record
			older.IssuedAt--
			if err := merge(signedRecord(t, remote, older)); err != nil || lease.Err() != nil {
				t.Fatal("older source revoked the live connection", err)
			}
			record.IssuedAt++
			if err := merge(signedRecord(t, remote, record)); err != nil {
				t.Fatal(err)
			}
			awaitSourceCancellation(lease, t)
		})
	}
}

func TestDialSourceExpiresAndOwnerCancellationDoesNotWaitForBookLock(t *testing.T) {
	for _, action := range []string{"expiry", "owner-stop"} {
		t.Run(action, func(t *testing.T) {
			owner, remote := testIdentity(t), testIdentity(t)
			lifetime, stop := context.WithCancel(t.Context())
			defer stop()
			b, err := OpenFor(t.Context(), lifetime, filepath.Join(t.TempDir(), "book.db"), owner)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = b.Close() })
			record := testRecord(remote, recordTime)
			record.ExpiresAt = record.IssuedAt + 1
			now := recordTime.Add(700 * time.Millisecond)
			r := sourceReceipt(t, b, signedRecord(t, remote, record), now)
			lease, cancel, err := r.AuthorizeAddressFor(t.Context(), t.Context(), "/ip4/192.168.1.8/tcp/4001", now)
			if err != nil {
				t.Fatal(err)
			}
			defer cancel()
			if action == "owner-stop" {
				// Simulate a pending store operation. Lifetime revocation cannot
				// wait for this lock or for the owner's operation-join phase.
				b.mu.Lock()
				stop()
				select {
				case <-lease.Done():
				case <-time.After(100 * time.Millisecond):
					b.mu.Unlock()
					t.Fatal("owner cancellation waited for a store operation")
				}
				b.mu.Unlock()
			} else {
				awaitSourceCancellation(lease, t)
			}
		})
	}
}
