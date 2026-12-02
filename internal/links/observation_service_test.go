package links

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/p2p/protocol/autonatv2"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
	"github.com/tanzir71/beacon/internal/links/reach"
)

func TestObservationOnlyRunPublishesItsActualRoleAndRegistersWithoutSharingDirectory(t *testing.T) {
	ip := localOffLinkIPv4(t).String()
	permission := lighthouse.NewSession()
	t.Cleanup(permission.Close)
	if err := permission.Enable(t.Context(), lighthouse.Observation, true); err != nil {
		t.Fatal(err)
	}
	a, b, c := loopbackService(t, "tcp", nil), loopbackService(t, "tcp", nil), loopbackService(t, "tcp", nil)
	books := make([]*addressbook.Book, 3)
	for index, service := range []*Service{a, b, c} {
		book, err := addressbook.Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), service.opts.Identity)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = book.Close() })
		books[index] = book
		service.opts.Records = book
		service.opts.AllowWAN = func() bool { return true }
		service.opts.AllowOutbound = func() bool { return false }
	}
	b.opts.Lighthouse = permission
	startTestService(t, b)
	address := listenWANTestAddress(t, b, "tcp", ip)
	wait := func(label string, check func() bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !check() {
			if time.Now().After(deadline) {
				t.Fatal(label)
			}
			time.Sleep(time.Millisecond)
		}
	}
	var serverWire []byte
	wait("observation service was not installed and signed", func() bool {
		serverWire, _ = b.LocalRecord(t.Context())
		record, err := addressbook.Verify(serverWire, time.Now())
		return err == nil && slices.Equal(record.Roles, []string{lighthouse.Observation}) && slices.Contains(record.Addresses, address) && slices.Contains(b.scope.h.Mux().Protocols(), autonatv2.DialProtocol)
	})
	for index, service := range []*Service{a, c} {
		book := books[0]
		if index == 1 {
			book = books[2]
		}
		if _, err := book.Import(t.Context(), serverWire, time.Now()); err != nil {
			t.Fatal(err)
		}
		startTestService(t, service)
		want := index + 1
		wait("observation client did not register its signed record", func() bool {
			records, err := books[1].Records(t.Context(), time.Now())
			return err == nil && len(records) == want
		})
	}
	wait("second observation client did not receive server self record", func() bool { return c.RecordSnapshot().Completed > 0 })
	records, err := books[2].Records(t.Context(), time.Now())
	if err != nil || len(records) != 1 {
		t.Fatal("observation-only registration shared the directory", len(records), err)
	}
	for _, book := range books {
		if contacts, err := book.Contacts(t.Context()); err != nil || len(contacts) != 0 {
			t.Fatal("observation registration invented human trust", err)
		}
	}
}

func TestIntroducedObservationClientVerifiesActualAddressWithoutPersonalPermission(t *testing.T) {
	ip := localOffLinkIPv4(t).String()
	for _, protocolName := range []string{"tcp", "quic-v1"} {
		t.Run(protocolName, func(t *testing.T) {
			permission := lighthouse.NewSession()
			t.Cleanup(permission.Close)
			if err := permission.Enable(t.Context(), lighthouse.Observation, true); err != nil {
				t.Fatal(err)
			}
			a, b := loopbackService(t, protocolName, nil), loopbackService(t, protocolName, nil)
			var books [2]*addressbook.Book
			for index, service := range []*Service{a, b} {
				book, err := addressbook.Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), service.opts.Identity)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = book.Close() })
				books[index] = book
				service.opts.Records = book
				service.opts.AllowWAN = func() bool { return true }
				service.opts.AllowOutbound = func() bool { return false }
				service.observationPrivateForTest = true
			}
			b.opts.Lighthouse = permission
			_, done := startTestService(t, b)
			serverAddress := listenWANTestAddress(t, b, protocolName, ip)
			wait := func(label string, check func() bool) {
				t.Helper()
				deadline := time.Now().Add(5 * time.Second)
				for !check() {
					if time.Now().After(deadline) {
						t.Fatal(label, a.ObservationSnapshot())
					}
					time.Sleep(time.Millisecond)
				}
			}
			var wire []byte
			wait("observer did not publish its real listener", func() bool {
				wire, _ = b.LocalRecord(t.Context())
				record, err := addressbook.Verify(wire, time.Now())
				return err == nil && slices.Contains(record.Addresses, serverAddress) && slices.Contains(record.Roles, lighthouse.Observation)
			})
			if _, err := books[0].Import(t.Context(), wire, time.Now()); err != nil {
				t.Fatal(err)
			}
			suffix := "tcp/0"
			if protocolName == "quic-v1" {
				suffix = "udp/0/quic-v1"
			}
			a.listenForTest = append(a.listenForTest, ma.StringCast(fmt.Sprintf("/ip4/%s/%s", ip, suffix)))
			startTestService(t, a)
			wait("automatic standard AutoNAT client did not verify its actual address", func() bool { return a.ObservationSnapshot().State == "reachable" })
			facts := a.ObservationSnapshot()
			if !facts.Available || facts.Observer != b.opts.Identity.NostrPublicKey().Hex() || facts.Address == "" || facts.CheckedAt == 0 || facts.ValidUntil <= facts.CheckedAt {
				t.Fatal("missing current native callback evidence", facts)
			}
			if got := a.ReachSnapshot(); got.State != reach.Unknown {
				t.Fatal("address reachability invented geographic Internet reach", got)
			}
			for _, book := range books {
				if contacts, err := book.Contacts(t.Context()); err != nil || len(contacts) != 0 {
					t.Fatal("automatic observation granted human trust", err)
				}
			}
			if budget, err := books[1].WANBudget(t.Context(), time.Now()); err != nil || budget.AdmittedHour != 1 {
				t.Fatal("actual callback bypassed shared destination ledger", budget, err)
			}
			if counts := b.DialSnapshot().Counts; counts.SignedRecord != 1 {
				t.Fatal("live network facts omitted the callback's native provenance", counts)
			}
			if err := permission.Disable(context.Background()); err != nil {
				t.Fatal(err)
			}
			// A completed check remains historical evidence until it expires or
			// its local authority changes. QUIC does not promise immediate remote
			// close detection; deliver the authentic current role withdrawal.
			if err := b.scope.exchange.refreshPublication(time.Now()); err != nil {
				t.Fatal(err)
			}
			withdrawal, err := b.LocalRecord(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if _, err := books[0].Import(t.Context(), withdrawal, time.Now()); err != nil {
				t.Fatal(err)
			}
			wait("revoked observer retained current address evidence", func() bool { return a.ObservationSnapshot().State != "reachable" })
			select {
			case err := <-done:
				t.Fatal("permission change incorrectly stopped an independently owned Run", err)
			default:
			}
		})
	}
}

func TestObservationContactsOwnerChecksTwoClientsWithBothTransports(t *testing.T) {
	ip := localOffLinkIPv4(t).String()
	permission := lighthouse.NewSession()
	t.Cleanup(permission.Close)
	if err := permission.Enable(t.Context(), lighthouse.Observation, true); err != nil {
		t.Fatal(err)
	}
	a, b, c := loopbackService(t, "tcp", nil), loopbackService(t, "tcp", nil), loopbackService(t, "tcp", nil)
	contacts := make([]*ContactsService, 3)
	for index, service := range []*Service{a, b, c} {
		contacts[index] = NewContactsService(service.opts.Identity, filepath.Join(t.TempDir(), "contacts.db"))
		startOfflineContacts(t, contacts[index])
		service.opts.Records = contacts[index]
		service.opts.AllowWAN = func() bool { return true }
		service.opts.AllowOutbound = func() bool { return false }
		service.observationPrivateForTest = true
		service.listenForTest = append(service.listenForTest,
			ma.StringCast(fmt.Sprintf("/ip4/%s/tcp/0", ip)),
			ma.StringCast(fmt.Sprintf("/ip4/%s/udp/0/quic-v1", ip)))
	}
	b.opts.Lighthouse = permission
	startTestService(t, b)
	var wire []byte
	wait := func(label string, check func() bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !check() {
			if time.Now().After(deadline) {
				t.Fatalf("%s: A=%+v C=%+v server traffic=%+v records=%+v", label, a.ObservationSnapshot(), c.ObservationSnapshot(), b.opts.Traffic.Snapshot(), b.RecordSnapshot())
			}
			time.Sleep(time.Millisecond)
		}
	}
	wait("actual observer publication missing", func() bool {
		wire, _ = b.LocalRecord(t.Context())
		record, err := addressbook.Verify(wire, time.Now())
		return err == nil && slices.Equal(record.Roles, []string{lighthouse.Observation}) && len(record.Addresses) >= 2
	})
	invitation, err := contacts[1].CreateInviteRecord(t.Context(), wire)
	if err != nil {
		t.Fatal(err)
	}
	for index, service := range []*Service{a, c} {
		store := contacts[index*2]
		if err := store.Accept(t.Context(), invitation.Text, "Observer"); err != nil {
			t.Fatal(err)
		}
		startTestService(t, service)
		wait("actual Contacts owner address check failed", func() bool { return service.ObservationSnapshot().State == "reachable" })
		t.Logf("client %d checked; observer traffic: %+v", index+1, b.opts.Traffic.Snapshot())
		if got := service.RecordSnapshot().Completed; got != 1 {
			t.Fatal("unchanged self record was registered repeatedly before one address check", got)
		}
		if service.ObservationSnapshot().Observer != b.opts.Identity.NostrPublicKey().Hex() {
			t.Fatal("address check used an unintroduced observer")
		}
		if got := service.RecordSnapshot().Imported; got != 0 {
			t.Fatal("observation service shared another client's record", got)
		}
	}
	if got, err := contacts[1].List(t.Context()); err != nil || len(got) != 0 {
		t.Fatal("observation checks created personal contacts", got, err)
	}
	before, err := a.LocalRecord(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := a.scope.h.Network().Listen(ma.StringCast(fmt.Sprintf("/ip4/%s/tcp/0", ip))); err != nil {
		t.Fatal(err)
	}
	var changed []byte
	wait("listener change did not produce a fresh signed self record", func() bool {
		if err := a.scope.exchange.refreshPublication(time.Now()); err != nil {
			t.Fatal(err)
		}
		changed, _ = a.LocalRecord(t.Context())
		return len(changed) > 0 && !bytes.Equal(before, changed)
	})
}
