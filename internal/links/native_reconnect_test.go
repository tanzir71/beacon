package links

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/links/reach"
)

// All entries are actually signed/approved throughout. Only target visibility
// is held until Internet permission is off, so their first sockets cannot reuse
// an earlier connection. This fixture grants no source or network permission.
type heldNativeSeedBook struct {
	*addressbook.Book
	observer string
	open     atomic.Bool
}

func (b *heldNativeSeedBook) SeedRoutes(ctx context.Context, now time.Time) ([]addressbook.SeedRoute, error) {
	routes, err := b.Book.SeedRoutes(ctx, now)
	if err != nil || b.open.Load() {
		return routes, err
	}
	return slices.DeleteFunc(routes, func(route addressbook.SeedRoute) bool { return route.Entry.PublicKey != b.observer }), nil
}

func TestBeaconOnlyNewTCPQUICAndPersistedReconnectSmoke(t *testing.T) {
	ip := localOffLinkIPv4(t).String()
	a, book := recordTestService(t, "tcp")
	observer, _ := recordTestService(t, "tcp")
	permission := lighthouse.NewSession()
	t.Cleanup(permission.Close)
	if err := permission.Enable(t.Context(), lighthouse.Observation, true); err != nil {
		t.Fatal(err)
	}
	observer.opts.Lighthouse, observer.opts.AllowWAN = permission, func() bool { return true }
	startTestService(t, observer)
	observerAddress := listenWANTestAddress(t, observer, "tcp", ip)
	source := &heldNativeSeedBook{Book: book, observer: observer.opts.Identity.NostrPublicKey().Hex()}
	a.opts.Records = source
	var internetAllowed atomic.Bool
	internetAllowed.Store(true)
	a.opts.AllowWAN, a.opts.AllowOutbound = internetAllowed.Load, func() bool { return true }
	a.observationPrivateForTest = true
	a.listenForTest = append(a.listenForTest, ma.StringCast(fmt.Sprintf("/ip4/%s/tcp/0", ip)), ma.StringCast(fmt.Sprintf("/ip4/%s/udp/0/quic-v1", ip)))
	now := time.Now()
	manifest := addressbook.SeedManifest{Version: 3, ID: "new-native-paths", Name: "Introduced native paths", IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix(), ReachFrom: []string{netip.PrefixFrom(netip.MustParseAddr(ip), 32).String()}, Entries: []addressbook.SeedEntry{{PublicKey: source.observer, PeerID: observer.opts.Identity.PeerID().String(), Addresses: []string{observerAddress}, Roles: []string{lighthouse.Observation}, ReachScope: "domestic"}}}
	var targets []*Service
	var targetBooks []*addressbook.Book
	var received [2]atomic.Int32
	for index, protocol := range []string{"tcp", "quic-v1"} {
		target, targetBook := recordTestService(t, protocol)
		target.opts.Records = &incomingBookFixture{Book: targetBook, allowed: a.opts.Identity.NostrPublicKey().Hex()}
		target.opts.AllowWAN = func() bool { return true }
		target.opts.Receive = func(_ context.Context, public string, body []byte) error {
			if public != a.opts.Identity.NostrPublicKey().Hex() || string(body) != "new Beacon socket" {
				t.Error("native private payload changed", public, string(body))
			}
			received[index].Add(1)
			return nil
		}
		startTestService(t, target)
		address := listenWANTestAddress(t, target, protocol, ip)
		manifest.Entries = append(manifest.Entries, addressbook.SeedEntry{PublicKey: target.opts.Identity.NostrPublicKey().Hex(), PeerID: target.opts.Identity.PeerID().String(), Addresses: []string{address}, Roles: []string{lighthouse.Rendezvous}, ReachScope: "domestic"})
		targets, targetBooks = append(targets, target), append(targetBooks, targetBook)
	}
	wire, err := addressbook.CreateSeedBundle(t.Context(), testIdentity(t), manifest, now)
	if err != nil {
		t.Fatal(err)
	}
	review, err := addressbook.ReviewSeedBundle(wire, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := book.ImportSeedBundle(t.Context(), wire, review.Digest, now); err != nil {
		t.Fatal(err)
	}
	startTestService(t, a)
	wait := func(label string, duration time.Duration, ready func() bool) {
		t.Helper()
		deadline := time.Now().Add(duration)
		for !ready() {
			if time.Now().After(deadline) {
				t.Fatal(label, a.Peers(), a.DialSnapshot())
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	wait("observer not ready", 5*time.Second, func() bool { return a.ReachSnapshot().State == reach.Country })
	waitRecordPublication(t, a)
	local, err := a.LocalRecord(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for index, target := range targets {
		if _, err := targetBooks[index].Import(t.Context(), local, time.Now()); err != nil {
			t.Fatal(err)
		}
		if err := target.refreshIngress(t.Context(), target.scope, [][]byte{local}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if counts := a.DialSnapshot().Counts; counts.ApprovedSeed != 1 {
		t.Fatal("targets connected before Internet was disabled", counts)
	}
	internetAllowed.Store(false)
	source.open.Store(true)
	a.RefreshPolicy()
	wait("new Beacon-only TCP/QUIC sockets were not admitted", 10*time.Second, func() bool { return len(a.PrivatePeerFamilies(time.Minute)) == 3 })
	for index, target := range targets {
		if err := a.SendVia(t.Context(), "beacon", target.opts.Identity.NostrPublicKey().Hex(), []byte("new Beacon socket")); err != nil {
			t.Fatal("new native delivery", index, err)
		}
		if err := a.SendVia(t.Context(), "internet", target.opts.Identity.NostrPublicKey().Hex(), []byte("wrong lane")); err == nil {
			t.Fatal("native path remained an Internet lane", index)
		}
	}
	if counts := a.DialSnapshot().Counts; counts.ApprovedSeed != 3 || received[0].Load() != 1 || received[1].Load() != 1 {
		t.Fatal("new paths bypassed admission or duplicated delivery", counts)
	}
	quicEndpoint, _ := ma.SplitLast(ma.StringCast(manifest.Entries[2].Addresses[0]))
	destination, _, valid := policy.DirectEndpoint(quicEndpoint)
	if !valid {
		t.Fatal("fixture QUIC endpoint invalid")
	}
	wrongSocket, err := a.scope.gater.listenQUICUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = wrongSocket.Close() }()
	if n, err := wrongSocket.WriteTo([]byte("wrong source interface"), &net.UDPAddr{IP: net.IP(destination.Addr().AsSlice()), Port: int(destination.Port())}); n != 0 || err == nil {
		t.Fatal("Beacon route borrowed another interface's UDP socket", n, err)
	}
	// Close the real TCP connection and let the existing scheduler respect its
	// ORIGINAL persisted 24-36 second retry. No clock, stored due time, receipt,
	// dial ranker, deadline or transport result is substituted for the retry.
	before := time.Now()
	if err := a.scope.h.Network().ClosePeer(targets[0].opts.Identity.PeerID()); err != nil {
		t.Fatal(err)
	}
	a.RefreshPolicy()
	wait("persisted Beacon reconnect did not arrive", 45*time.Second, func() bool {
		return a.DialSnapshot().Counts.ApprovedSeed == 4 && len(a.PrivatePeerFamilies(time.Minute)) == 3
	})
	if time.Since(before) < 15*time.Second {
		t.Fatal("reconnect erased persisted backoff", time.Since(before))
	}
	if err := a.SendVia(t.Context(), "beacon", targets[0].opts.Identity.NostrPublicKey().Hex(), []byte("new Beacon socket")); err != nil {
		t.Fatal("reconnected native delivery", err)
	}
	if received[0].Load() != 2 || received[1].Load() != 1 || a.InternetConnectionCount() != 0 {
		t.Fatal("reconnect lost family/accounting", received[0].Load(), received[1].Load(), a.InternetConnectionCount())
	}
	pending := a.scope.gater.bindNativeDial(t.Context(), targets[1].opts.Identity.NostrPublicKey().Hex(), quicEndpoint)
	if pending == nil || pending.ctx.Err() != nil {
		t.Fatal("current observer did not bind pending validity")
	}
	defer pending.close()
	if err := a.scope.h.Network().ClosePeer(observer.opts.Identity.PeerID()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-pending.ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("pending dial outlived its actual observer source")
	}
	if _, err := book.SetSeedEnabled(t.Context(), review.Key, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	wait("revoked native sources did not join", 5*time.Second, func() bool { return a.opts.Connections.Snapshot().Total == 0 })
}
