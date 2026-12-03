package links

import (
	"context"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestRendezvousServesSignedRecordsOverActualWANWithoutAcceptingPersonalMessages(t *testing.T) {
	ip := localOffLinkIPv4(t).String()
	for _, protocol := range []string{"tcp", "quic-v1", "beacon-tcp"} {
		t.Run(protocol, func(t *testing.T) {
			beaconServer := protocol == "beacon-tcp"
			if beaconServer {
				protocol = "tcp"
			}
			permission := lighthouse.NewSession()
			t.Cleanup(permission.Close)
			if err := permission.Enable(t.Context(), lighthouse.Rendezvous, true); err != nil {
				t.Fatal(err)
			}
			var received atomic.Int32
			a, b, c := loopbackService(t, protocol, nil), loopbackService(t, protocol, func(context.Context, string, []byte) error { received.Add(1); return nil }), loopbackService(t, protocol, nil)
			services := []*Service{a, b, c}
			books := make([]*addressbook.Book, len(services))
			for index, service := range services {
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
			if beaconServer {
				b.opts.AllowWAN, b.opts.AllowOutbound = nil, func() bool { return true }
			}
			cancel, done := startTestService(t, b)
			serverAddress := listenWANTestAddress(t, b, protocol, ip)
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
			wait("actual rendezvous listener/role was not signed", func() bool {
				serverWire, _ = b.scope.exchange.current()
				record, err := addressbook.Verify(serverWire, time.Now())
				return err == nil && slices.Equal(record.Roles, []string{lighthouse.Rendezvous}) && slices.Contains(record.Addresses, serverAddress)
			})
			if b.opts.Connections.Limit() != policy.LighthouseConnections {
				t.Fatal("active role did not own its declared connection ceiling")
			}
			if records, err := books[1].Records(t.Context(), time.Now()); err != nil || len(records) != 0 {
				t.Fatal("server already knew its incoming clients", err)
			}
			if _, err := books[0].Import(t.Context(), serverWire, time.Now()); err != nil {
				t.Fatal(err)
			}
			startTestService(t, a)
			wait("unintroduced signed client could not register with explicit rendezvous", func() bool {
				records, err := books[1].Records(t.Context(), time.Now())
				return err == nil && len(records) == 1
			})
			if _, err := books[2].Import(t.Context(), serverWire, time.Now()); err != nil {
				t.Fatal(err)
			}
			startTestService(t, c)
			wait("second client did not discover the first authentic record", func() bool {
				records, err := books[2].Records(t.Context(), time.Now())
				if err != nil {
					return false
				}
				for _, wire := range records {
					record, err := addressbook.Verify(wire, time.Now())
					if err == nil && record.PublicKey == a.opts.Identity.NostrPublicKey().Hex() {
						return true
					}
				}
				return false
			})
			if err := a.SendVia(t.Context(), "internet", b.opts.Identity.NostrPublicKey().Hex(), []byte("directory consent is not personal-message consent")); err == nil || received.Load() != 0 {
				t.Fatal("rendezvous implicitly enabled private message reception", err)
			}
			if beaconServer && b.opts.Traffic.Snapshot().PayloadBytes == 0 {
				t.Fatal("explicit standalone role bypassed native byte accounting")
			}
			for _, book := range books {
				if contacts, err := book.Contacts(t.Context()); err != nil || len(contacts) != 0 {
					t.Fatal("directory registration granted human trust", err)
				}
			}
			if err := permission.Disable(t.Context()); err != nil {
				t.Fatal(err)
			}
			wait("revoking the role retained its actual WAN sockets", func() bool { return b.opts.Connections.Snapshot().PeerInternet == 0 })
			if wire, _ := b.scope.exchange.current(); len(wire) != 0 {
				record, err := addressbook.Verify(wire, time.Now())
				if err != nil || len(record.Roles) != 0 {
					t.Fatal("stopped role continued advertising an old signed claim", err)
				}
			}
			cancel()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("rendezvous Run did not join")
			}
			if b.opts.Connections.Limit() != policy.MaxConnections || b.opts.Connections.Snapshot().Total != 0 {
				t.Fatal("role cleanup leaked its native capacity")
			}
		})
	}
}
