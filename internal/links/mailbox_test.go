package links

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
)

func startMailboxEventStore(t *testing.T, id *identity.Identity) *events.Service {
	t.Helper()
	store := events.NewService(events.Options{Identity: id, DatabasePath: filepath.Join(t.TempDir(), "events.db")})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- store.Run(ctx) }()
	var once sync.Once
	t.Cleanup(func() {
		once.Do(func() {
			cancel()
			select {
			case err := <-done:
				if err != nil {
					t.Error(err)
				}
			case <-time.After(5 * time.Second):
				t.Error("mailbox store did not join")
			}
		})
	})
	deadline := time.Now().Add(5 * time.Second)
	for !store.Ready() {
		if time.Now().After(deadline) {
			t.Fatal("mailbox store not ready")
		}
		time.Sleep(time.Millisecond)
	}
	return store
}

func TestMailboxNativeSessionSmoke(t *testing.T) {
	mailboxNativeSessionSmoke(t, false)
}

func TestMailboxOnlyNativeSessionSmoke(t *testing.T) {
	mailboxNativeSessionSmoke(t, true)
}

func mailboxNativeSessionSmoke(t *testing.T, mailboxOnly bool) {
	ip := localOffLinkIPv4(t).String()
	for _, kind := range []string{"tcp", "quic-v1"} {
		t.Run(kind, func(t *testing.T) {
			permission := lighthouse.NewSession()
			t.Cleanup(permission.Close)
			if err := permission.Enable(t.Context(), lighthouse.Mailbox, false); err == nil {
				t.Fatal("unspecific action enabled mailbox")
			}
			if err := permission.Enable(t.Context(), lighthouse.Mailbox, true); err != nil {
				t.Fatal(err)
			}
			a, b, c := loopbackService(t, kind, nil), loopbackService(t, kind, nil), loopbackService(t, kind, nil)
			all := []*Service{a, b, c}
			var allowA atomic.Bool
			allowA.Store(true)
			books := make([]*addressbook.Book, 3)
			stores := make([]*events.Service, 3)
			for index, service := range all {
				store := startMailboxEventStore(t, service.opts.Identity)
				stores[index] = store
				book, err := addressbook.Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), service.opts.Identity)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = book.Close() })
				books[index] = book
				service.opts.Records = book
				service.opts.AllowWAN = func() bool { return true }
				service.opts.AllowOutbound = func() bool { return false }
				if mailboxOnly && index != 1 {
					service.opts.AllowWAN = func() bool { return false }
					service.opts.AllowMailbox = func() bool { return true }
					if index == 0 {
						service.opts.AllowMailbox = allowA.Load
					}
				}
				listen := fmt.Sprintf("/ip4/%s/tcp/0", ip)
				if kind == "quic-v1" {
					listen = fmt.Sprintf("/ip4/%s/udp/0/quic-v1", ip)
				}
				service.listenForTest = append(service.listenForTest, ma.StringCast(listen))
			}
			b.opts.Lighthouse = permission
			b.opts.Mailbox = stores[1]
			startTestService(t, b)
			deadline := time.Now().Add(5 * time.Second)
			var wire []byte
			for {
				wire, _ = b.LocalRecord(t.Context())
				record, err := addressbook.Verify(wire, time.Now())
				if err == nil && slices.Equal(record.Roles, []string{lighthouse.Mailbox}) {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("actual mailbox publication missing", b.LighthouseSnapshot(), err)
				}
				time.Sleep(time.Millisecond)
			}
			for _, index := range []int{0, 2} {
				service := all[index]
				startTestService(t, service)
				if _, err := books[index].Import(t.Context(), wire, time.Now()); err != nil {
					t.Fatal(err)
				}
				receipt, err := books[index].ReserveDial(t.Context(), wire, time.Now())
				if err != nil || !receipt.Granted() {
					t.Fatal("mailbox source not due", err)
				}
				info, _, _, err := recordIntroduction(wire, time.Now())
				if err != nil {
					t.Fatal(err)
				}
				if err := service.introduceWithRecord(t.Context(), service.scope, info, false, wire, receipt); err != nil {
					t.Fatal("native mailbox connection", err)
				}
			}
			mailbox := b.opts.Identity.NostrPublicKey().Hex()
			recipient := c.opts.Identity.NostrPublicKey().Hex()
			if mailboxOnly {
				if err := a.Send(t.Context(), mailbox, []byte("private delivery must remain disabled")); err == nil {
					t.Fatal("mailbox permission enabled private delivery")
				}
				var contactAddresses []string
				for _, address := range c.scope.h.Addrs() {
					contactAddresses = append(contactAddresses, address.String()+"/p2p/"+c.scope.localID.String())
				}
				contactWire := routeRecord(t, c, contactAddresses, time.Now())
				info, _, _, err := recordIntroduction(contactWire, time.Now())
				if err != nil {
					t.Fatal(err)
				}
				if _, err := books[0].Import(t.Context(), contactWire, time.Now()); err != nil {
					t.Fatal(err)
				}
				receipt, err := books[0].ReserveDial(t.Context(), contactWire, time.Now())
				if err != nil || !receipt.Granted() {
					t.Fatal(err)
				}
				before := a.DialSnapshot().Counts
				if err := a.introduceWithRecord(t.Context(), a.scope, info, false, contactWire, receipt); err == nil {
					t.Fatal("mailbox permission dialed a contact")
				}
				if after := a.DialSnapshot().Counts; before != after {
					t.Fatal("rejected contact reached native dial", before, after)
				}
			}
			if _, err := stores[0].Send(t.Context(), recipient, "native encrypted mailbox packet"); err != nil {
				t.Fatal(err)
			}
			packets, err := stores[0].WrappedEvents(t.Context())
			if err != nil || len(packets) != 1 {
				t.Fatal("missing actual envelope", err)
			}
			accepted, err := a.StoreInMailbox(t.Context(), mailbox, packets[0])
			if err != nil || !events.VerifyMailboxAcceptance(accepted, mailbox, recipient, accepted.Event, time.Now()) {
				t.Fatal("native store lost signed commitment", accepted, err)
			}
			wrong, err := a.FetchMailbox(t.Context(), mailbox, "")
			if err != nil || len(wrong.Events) != 0 {
				t.Fatal("sender obtained another recipient's mailbox", wrong, err)
			}
			page, err := c.FetchMailbox(t.Context(), mailbox, "")
			if err != nil || len(page.Events) != 1 || !bytes.Equal(page.Events[0].Payload, packets[0]) {
				t.Fatal("authenticated recipient could not retrieve", page, err)
			}
			if _, err := stores[2].ReceiveVia(t.Context(), events.PathBeaconMailbox, page.Events[0].Payload); err != nil {
				t.Fatal("recipient did not consume actual event", err)
			}
			if err := c.RemoveFromMailbox(t.Context(), mailbox, page.Events[0].Acceptance.Event); err != nil {
				t.Fatal("native retirement failed", err)
			}
			// A forged recipient field cannot reach persistence, even on an already
			// authenticated connection. This is the caller's fourth total request.
			stream, err := a.scope.h.NewStream(network.WithNoDial(t.Context(), "mailbox malformed request"), b.scope.localID, mailboxProtocol)
			if err != nil {
				t.Fatal(err)
			}
			if err := a.scope.exchange.writeFrame(stream, []byte(`{"version":1,"operation":"page","recipient":"`+recipient+`"}`)); err != nil {
				t.Fatal(err)
			}
			if _, release, err := a.scope.exchange.readFrame(stream); err == nil {
				release()
				t.Fatal("request-selected recipient was accepted")
			}
			_ = stream.Reset()
			if mailboxOnly {
				allowA.Store(false)
				a.RefreshPolicy()
				if _, err := a.StoreInMailbox(t.Context(), mailbox, packets[0]); err == nil {
					t.Fatal("withdrawn mailbox policy accepted another store")
				}
				deadline := time.Now().Add(5 * time.Second)
				for len(a.scope.h.Network().ConnsToPeer(b.scope.localID)) > 0 {
					if time.Now().After(deadline) {
						t.Fatal("withdrawn mailbox connection did not retire")
					}
					time.Sleep(time.Millisecond)
				}
			}
			old := permission.Capture()
			if err := permission.Disable(t.Context()); err != nil {
				t.Fatal(err)
			}
			if err := permission.Enable(t.Context(), lighthouse.Mailbox, true); err != nil {
				t.Fatal(err)
			}
			if old.Enabled() || b.scope.gater.publicMailbox() {
				t.Fatal("old native owner borrowed new session permission")
			}
			withdrawn, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
			defer cancel()
			if _, err := c.FetchMailbox(withdrawn, mailbox, ""); err == nil {
				t.Fatal("revoked native mailbox remained usable")
			}
			for _, service := range all {
				usage := service.opts.Traffic.Snapshot()
				if usage.PayloadBytes <= 0 || usage.PayloadBytes+usage.PendingBytes > usage.LimitBytes {
					t.Fatal("mailbox escaped shared native allowance", usage)
				}
			}
		})
	}
}
