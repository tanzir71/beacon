package links

import (
	"context"
	"fmt"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
	"github.com/tanzir71/beacon/internal/links/reach"
)

func TestLiveDomesticConnectionCarriesBeaconWithInternetDisabledSmoke(t *testing.T) {
	for _, protocol := range []string{"tcp", "quic-v1"} {
		t.Run(protocol, func(t *testing.T) { liveDomesticConnectionSmoke(t, protocol) })
	}
}

func liveDomesticConnectionSmoke(t *testing.T, protocol string) {
	t.Helper()
	ip := localOffLinkIPv4(t).String()
	a, book := recordTestService(t, protocol)
	b, remoteBook := recordTestService(t, protocol)
	b.opts.Records = &incomingBookFixture{Book: remoteBook, allowed: a.opts.Identity.NostrPublicKey().Hex()}
	var received atomic.Int32
	b.opts.Receive = func(_ context.Context, sender string, body []byte) error {
		if sender != a.opts.Identity.NostrPublicKey().Hex() || string(body) != "domestic Beacon payload" {
			t.Error("native private payload changed", sender, string(body))
		}
		received.Add(1)
		return nil
	}
	permission := lighthouse.NewSession()
	t.Cleanup(permission.Close)
	if err := permission.Enable(t.Context(), lighthouse.Observation, true); err != nil {
		t.Fatal(err)
	}
	var internetAllowed atomic.Bool
	internetAllowed.Store(true)
	a.opts.AllowWAN, b.opts.AllowWAN = internetAllowed.Load, func() bool { return true }
	a.opts.AllowOutbound = func() bool { return true }
	b.opts.Lighthouse = permission
	a.observationPrivateForTest = true
	suffix := "tcp/0"
	if protocol == "quic-v1" {
		suffix = "udp/0/quic-v1"
	}
	a.listenForTest = append(a.listenForTest, ma.StringCast(fmt.Sprintf("/ip4/%s/%s", ip, suffix)))
	startTestService(t, b)
	address := listenWANTestAddress(t, b, protocol, ip)
	now := time.Now()
	manifest := addressbook.SeedManifest{Version: 3, ID: "domestic-delivery", Name: "Introduced domestic lighthouse", IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix(), ReachFrom: []string{netip.PrefixFrom(netip.MustParseAddr(ip), 32).String()}, Entries: []addressbook.SeedEntry{{PublicKey: b.opts.Identity.NostrPublicKey().Hex(), PeerID: b.opts.Identity.PeerID().String(), Addresses: []string{address}, Roles: []string{lighthouse.Observation}, ReachScope: "domestic"}}}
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
	deadline := time.Now().Add(5 * time.Second)
	for a.ReachSnapshot().State != reach.Country {
		if time.Now().After(deadline) {
			t.Fatal("actual domestic answer not ready", a.ReachSnapshot())
		}
		time.Sleep(time.Millisecond)
	}
	waitRecordPublication(t, a)
	localWire, err := a.LocalRecord(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := remoteBook.Import(t.Context(), localWire, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := b.refreshIngress(t.Context(), b.scope, [][]byte{localWire}, time.Now()); err != nil {
		t.Fatal(err)
	}
	before := a.DialSnapshot().Counts.ApprovedSeed
	internetAllowed.Store(false)
	a.RefreshPolicy()
	if err := a.SendVia(t.Context(), "beacon", b.opts.Identity.NostrPublicKey().Hex(), []byte("domestic Beacon payload")); err != nil {
		t.Fatal("disabling Internet stranded a known domestic Beacon path", err)
	}
	if err := a.SendVia(t.Context(), "internet", b.opts.Identity.NostrPublicKey().Hex(), []byte("wrong family")); err == nil {
		t.Fatal("domestic path remained an Internet delivery lane")
	}
	if received.Load() != 1 || a.DialSnapshot().Counts.ApprovedSeed != before {
		t.Fatal("family change added a dial or duplicated delivery", received.Load(), a.DialSnapshot())
	}
	if peers := a.PrivatePeerFamilies(time.Minute); len(peers) != 1 || peers[0].Family != "beacon" || peers[0].Evidence != "authenticated-beacon-stream" {
		t.Fatal("domestic path was presented as LAN/Internet", peers)
	}
	// A separately owned AutoNAT callback may be retiring after policy changes;
	// keep its resources counted until its actual native cleanup joins.
	deadline = time.Now().Add(5 * time.Second)
	for a.opts.Connections.Snapshot().Total != 1 || a.InternetConnectionCount() != 0 {
		if time.Now().After(deadline) {
			t.Fatal("policy-disallowed auxiliary sockets did not join", a.opts.Connections.Snapshot(), a.InternetConnectionCount())
		}
		time.Sleep(time.Millisecond)
	}
	if physical := a.opts.Connections.Snapshot(); physical.Total != 1 || physical.PeerInternet != 1 || a.InternetConnectionCount() != 0 {
		t.Fatal("logical family escaped physical resource admission", physical, a.InternetConnectionCount())
	}
	if state := a.ReachSnapshot(); state.State != reach.Country {
		t.Fatal("delivery relabelled domestic reach as LAN", state)
	}
	if _, err := book.SetSeedEnabled(t.Context(), review.Key, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := a.SendVia(t.Context(), "beacon", b.opts.Identity.NostrPublicKey().Hex(), []byte("revoked")); err == nil {
		t.Fatal("revoked curator authority retained a Beacon lane")
	}
	deadline = time.Now().Add(5 * time.Second)
	for a.opts.Connections.Snapshot().Total != 0 {
		if time.Now().After(deadline) {
			t.Fatal("revoked native socket did not join")
		}
		time.Sleep(time.Millisecond)
	}
}
