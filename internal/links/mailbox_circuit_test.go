package links

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"github.com/libp2p/go-libp2p/core/network"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
)

type mailboxCircuitBook struct{ *relaySmokeBook }

func (*mailboxCircuitBook) IncomingAllowed(string) bool { return false }

// One actual encrypted mailbox exchange over a guarded limited circuit. Relay
// and mailbox sources are independently signed; no direct mailbox dial exists.
func TestMailboxOnlyCircuitSmoke(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	ip := localOffLinkIPv4(t).String()
	r, a, b := loopbackService(t, "tcp", nil), loopbackService(t, "tcp", nil), loopbackService(t, "tcp", nil)
	books := map[*Service]*mailboxCircuitBook{}
	var ordinaryB atomic.Bool
	stores := map[*Service]*events.Service{}
	for _, service := range []*Service{r, a, b} {
		book, err := addressbook.Open(ctx, filepath.Join(t.TempDir(), "book.db"), service.opts.Identity)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = book.Close() })
		books[service] = &mailboxCircuitBook{&relaySmokeBook{Book: book}}
		service.opts.Records = books[service]
		service.opts.AllowOutbound = func() bool { return false }
		service.opts.AllowWAN = func() bool { return service == r || service == b && ordinaryB.Load() }
		if service != r {
			service.opts.AllowMailbox = func() bool { return true }
		}
		service.listenForTest = append(service.listenForTest, ma.StringCast(fmt.Sprintf("/ip4/%s/tcp/0", ip)))
		stores[service] = startMailboxEventStore(t, service.opts.Identity)
	}
	for service, role := range map[*Service]string{r: lighthouse.Relay, b: lighthouse.Mailbox} {
		permission := lighthouse.NewSession()
		t.Cleanup(permission.Close)
		if err := permission.Enable(ctx, role, true); err != nil {
			t.Fatal(err)
		}
		service.opts.Lighthouse = permission
	}
	b.opts.Mailbox = stores[b]
	startTestService(t, r)
	startTestService(t, a)
	startTestService(t, b)
	wait := func(description string, ready func() bool) {
		t.Helper()
		for !ready() {
			select {
			case <-ctx.Done():
				t.Fatal(description, ctx.Err())
			case <-time.After(10 * time.Millisecond):
			}
		}
	}
	var relayWire []byte
	wait("actual relay publication", func() bool {
		relayWire, _ = r.LocalRecord(ctx)
		record, err := addressbook.Verify(relayWire, time.Now())
		return err == nil && slices.Contains(record.Roles, lighthouse.Relay)
	})
	sign := func(service *Service, addresses, roles []string, issued time.Time) []byte {
		t.Helper()
		wire, err := addressbook.Sign(ctx, service.opts.Identity, addressbook.Record{PublicKey: service.opts.Identity.NostrPublicKey().Hex(), PeerID: service.scope.localID.String(), Addresses: addresses, Roles: roles, IssuedAt: issued.Unix(), ExpiresAt: issued.Add(time.Hour).Unix()}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return wire
	}
	unknown := ma.StringCast(fmt.Sprintf("/ip4/%s/tcp/1/p2p/%s/p2p-circuit", ip, r.scope.localID))
	if a.scope.gater.permitsRoute(unknown) || a.scope.gater.InterceptAddrDial(b.scope.localID, unknown) {
		t.Fatal("circuit destination introduced its own relay")
	}
	for _, service := range []*Service{a, b} {
		if _, err := books[service].Import(ctx, relayWire, time.Now()); err != nil {
			t.Fatal(err)
		}
		if service == b {
			if err := b.refreshIngress(ctx, b.scope, [][]byte{relayWire}, time.Now()); err != nil {
				t.Fatal(err)
			}
			var addresses []string
			for _, address := range b.scope.h.Addrs() {
				addresses = append(addresses, address.String()+"/p2p/"+b.scope.localID.String())
			}
			// Keep this independently supplied direct introduction newer than
			// the fixture's automatic first reservation/publication update.
			wire := sign(b, addresses, []string{lighthouse.Mailbox}, time.Now().Add(2*time.Second))
			if _, err := books[r].Import(ctx, wire, time.Now()); err != nil {
				t.Fatal(err)
			}
			info, _, _, err := recordIntroduction(wire, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			receipt, err := books[r].Book.ReserveDial(ctx, wire, time.Now())
			if err != nil || !receipt.Granted() {
				t.Fatal(err)
			}
			if err := r.introduceWithRecord(ctx, r.scope, info, false, wire, receipt); err != nil {
				t.Fatal("incoming introduced relay", err)
			}
			connections := b.scope.h.Network().ConnsToPeer(r.scope.localID)
			if len(connections) != 1 || connections[0].Stat().Direction != network.DirInbound {
				t.Fatal("incoming relay path was substituted", connections)
			}
			ordinaryB.Store(true)
			personal := b.scope.gater.privateReceptionAllowed(r.scope.localID, connections[0].RemoteMultiaddr())
			ordinaryB.Store(false)
			if personal {
				t.Fatal("relay infrastructure silently granted personal reception")
			}
			continue
		}
		info, _, _, err := recordIntroduction(relayWire, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		receipt, err := books[service].Book.ReserveDial(ctx, relayWire, time.Now())
		if err != nil || !receipt.Granted() {
			t.Fatal(err)
		}
		if err := service.introduceWithRecord(ctx, service.scope, info, false, relayWire, receipt); err != nil {
			t.Fatal("introduced relay", err)
		}
	}
	wait("native relay reservations", func() bool {
		return a.scope.relayClient.publicationCandidate() != nil && b.scope.relayClient.publicationCandidate() != nil
	})
	now := time.Now().Add(time.Second)
	mailboxWire := sign(b, []string{b.scope.relayClient.publicationCandidate().String() + "/p2p/" + b.scope.localID.String()}, []string{lighthouse.Mailbox}, now)
	if _, err := books[a].Import(ctx, mailboxWire, time.Now()); err != nil {
		t.Fatal(err)
	}
	info, _, _, err := recordIntroduction(mailboxWire, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := books[a].Book.ReserveDial(ctx, mailboxWire, time.Now())
	if err != nil || !receipt.Granted() {
		t.Fatal(err)
	}
	if err := a.introduceWithRecord(ctx, a.scope, info, false, mailboxWire, receipt); err != nil {
		t.Fatal("introduced mailbox circuit", err)
	}
	connections := a.scope.h.Network().ConnsToPeer(b.scope.localID)
	if len(connections) != 1 || !connections[0].Stat().Limited || a.scope.h.Network().Connectedness(b.scope.localID) != network.Limited {
		t.Fatal("mailbox bypassed the limited circuit", connections)
	}
	mailbox := b.opts.Identity.NostrPublicKey().Hex()
	targets, err := a.MailboxTargets(ctx)
	if err != nil || !slices.Equal(targets, []string{mailbox}) {
		t.Fatal("relay identity became a mailbox or limited mailbox disappeared", targets, err)
	}
	if err := a.Send(ctx, mailbox, []byte("private direct payload must remain disabled")); err == nil {
		t.Fatal("forwarding permission enabled private delivery")
	}
	authorID := testIdentity(t)
	author := startMailboxEventStore(t, authorID)
	contactWire, err := addressbook.Sign(ctx, authorID, addressbook.Record{PublicKey: authorID.NostrPublicKey().Hex(), PeerID: authorID.PeerID().String(), Addresses: []string{a.scope.relayClient.publicationCandidate().String() + "/p2p/" + authorID.PeerID().String()}, Roles: []string{}, IssuedAt: time.Now().Unix(), ExpiresAt: time.Now().Add(time.Hour).Unix()}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := books[a].Import(ctx, contactWire, time.Now()); err != nil {
		t.Fatal(err)
	}
	contact, _, _, err := recordIntroduction(contactWire, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	contactReceipt, err := books[a].Book.ReserveDial(ctx, contactWire, time.Now())
	if err != nil || !contactReceipt.Granted() {
		t.Fatal(err)
	}
	before := a.DialSnapshot().Counts
	if err := a.introduceWithRecord(ctx, a.scope, contact, false, contactWire, contactReceipt); err == nil {
		t.Fatal("mailbox infrastructure permitted a contact circuit")
	}
	if after := a.DialSnapshot().Counts; after != before {
		t.Fatal("rejected contact reached native circuit dialing", before, after)
	}
	sent, err := author.Send(ctx, a.opts.Identity.NostrPublicKey().Hex(), "an encrypted mailbox copy through an independently introduced lighthouse")
	if err != nil {
		t.Fatal(err)
	}
	packets, err := author.WrappedEvents(ctx)
	if err != nil || len(packets) != 1 {
		t.Fatal(err)
	}
	var outer nostr.Event
	if err := json.Unmarshal(packets[0], &outer); err != nil {
		t.Fatal(err)
	}
	acceptance, err := a.StoreInMailbox(ctx, mailbox, packets[0])
	if err != nil || !events.VerifyMailboxAcceptance(acceptance, mailbox, a.opts.Identity.NostrPublicKey().Hex(), outer.ID.Hex(), time.Now()) {
		t.Fatal("named circuit retention", acceptance, err)
	}
	page, err := a.FetchMailbox(ctx, mailbox, "")
	if err != nil || len(page.Events) != 1 {
		t.Fatal("authenticated circuit fetch", page, err)
	}
	proof, err := stores[a].ReceiveVia(ctx, events.PathBeaconMailbox, page.Events[0].Payload)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := author.ReceiveVia(ctx, events.PathBeaconMailbox, proof); err != nil {
		t.Fatal(err)
	}
	messages, err := author.Messages(ctx, a.opts.Identity.NostrPublicKey().Hex())
	if err != nil || len(messages) != 1 || messages[0].ID != sent.ID || messages[0].Status != "delivered" {
		t.Fatal(messages, err)
	}
	wait("committed circuit copy deletion", func() bool { return a.RemoveFromMailbox(ctx, mailbox, acceptance.Event) == nil })
	left, err := stores[b].MailboxPage(ctx, a.opts.Identity.NostrPublicKey().Hex(), "")
	if err != nil || len(left.Events) != 0 {
		t.Fatal("committed copy retained", left, err)
	}
	changed := sign(r, []string{r.scope.h.Addrs()[0].String() + "/p2p/" + r.scope.localID.String()}, []string{}, now.Add(time.Second))
	if _, err := books[a].Import(ctx, changed, time.Now()); err != nil {
		t.Fatal(err)
	}
	wait("revoked relay retired mailbox circuit", connections[0].IsClosed)
	if _, err := a.FetchMailbox(ctx, mailbox, ""); err == nil {
		t.Fatal("withdrawn forwarding source remained usable")
	}
	for _, service := range []*Service{r, a, b} {
		usage := service.opts.Traffic.Snapshot()
		if usage.PayloadBytes <= 0 || usage.PayloadBytes+usage.PendingBytes > usage.LimitBytes {
			t.Fatal("circuit escaped shared encrypted-byte limits", usage)
		}
	}
}
