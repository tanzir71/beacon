package addressbook

import (
	"bytes"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestLocalRecordPublicationRefreshesAtSixHoursAndAddressChange(t *testing.T) {
	id := testIdentity(t)
	path := filepath.Join(t.TempDir(), "book.db")
	b, err := Open(t.Context(), path, id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	addresses := []string{"/ip4/192.168.1.8/tcp/4001/p2p/" + id.PeerID().String()}
	wire, changed, err := b.PublishLocal(t.Context(), addresses, recordTime)
	if err != nil || !changed {
		t.Fatal("initial publication", err)
	}
	r, err := Verify(wire, recordTime)
	if err != nil || r.PeerID != id.PeerID().String() || r.ExpiresAt-r.IssuedAt != 86400 {
		t.Fatal("invalid self record", err)
	}
	again, changed, err := b.PublishLocal(t.Context(), addresses, recordTime.Add(6*time.Hour-time.Second))
	if err != nil || changed || !bytes.Equal(again, wire) {
		t.Fatal("unchanged record republished too early", err)
	}
	refreshed, changed, err := b.PublishLocal(t.Context(), addresses, recordTime.Add(6*time.Hour))
	if err != nil || !changed || bytes.Equal(refreshed, wire) {
		t.Fatal("six-hour publication missing", err)
	}
	addresses[0] = "/ip4/192.168.1.8/tcp/4002/p2p/" + id.PeerID().String()
	now := recordTime.Add(6 * time.Hour)
	updated, changed, err := b.PublishLocal(t.Context(), addresses, now)
	if err != nil || !changed {
		t.Fatal("new listener was not published", err)
	}
	next, err := Verify(updated, now)
	previous, _ := Verify(refreshed, now)
	if err != nil || next.IssuedAt <= previous.IssuedAt || next.Addresses[0] != addresses[0] {
		t.Fatal("same-second address update could lose high-water ordering", err)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	b, err = Open(t.Context(), path, id)
	if err != nil {
		t.Fatal(err)
	}
	addresses[0] = "/ip4/192.168.1.8/tcp/4003/p2p/" + id.PeerID().String()
	restarted, changed, err := b.PublishLocal(t.Context(), addresses, now)
	if err != nil || !changed {
		t.Fatal("restart lost self publication", err)
	}
	latest, err := Verify(restarted, now)
	if err != nil || latest.IssuedAt <= next.IssuedAt {
		t.Fatal("restart reused an older issue time", err)
	}
	if records, err := b.Records(t.Context(), now); err != nil || len(records) != 0 {
		t.Fatal("self record consumed a remote warm-book slot", err)
	}
	if contacts, err := b.Contacts(t.Context()); err != nil || len(contacts) != 0 {
		t.Fatal("publication created a contact", err)
	}
}

func TestLocalPublicationRefusesMissingAddressesAndCorruptStoredOwner(t *testing.T) {
	id := testIdentity(t)
	path := filepath.Join(t.TempDir(), "book.db")
	b, err := Open(t.Context(), path, id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	addresses := []string{"/ip4/192.168.1.8/tcp/4001/p2p/" + id.PeerID().String()}
	if _, _, err := b.PublishLocal(t.Context(), addresses, recordTime); err != nil {
		t.Fatal(err)
	}
	if wire, _, err := b.PublishLocal(t.Context(), nil, recordTime); err == nil || len(wire) != 0 {
		t.Fatal("missing listeners served stale record")
	}
	var payload string
	if err := b.db.QueryRowContext(t.Context(), "SELECT payload FROM local_record WHERE singleton=1").Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains([]byte(payload), []byte(addresses[0])) {
		t.Fatal("local record stored as plaintext")
	}
	if _, err := b.db.ExecContext(t.Context(), "UPDATE local_record SET payload=?", payload+"!"); err != nil {
		t.Fatal(err)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	if reopened, err := Open(t.Context(), path, id); !errors.Is(err, ErrStore) {
		if reopened != nil {
			_ = reopened.Close()
		}
		t.Fatal("corrupt publication accepted", err)
	}
}
