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

func TestBeaconOnlyColdObservationTCPQUICSmoke(t *testing.T) {
	for _, protocol := range []string{"tcp", "quic-v1"} {
		t.Run(protocol, func(t *testing.T) { coldObservationSmoke(t, protocol, false, false) })
	}
	t.Run("cautious", func(t *testing.T) { coldObservationSmoke(t, "tcp", false, true) })
}

func TestUnqualifiedColdObservationCannotCarryApplicationTrafficSmoke(t *testing.T) {
	coldObservationSmoke(t, "tcp", true, false)
}

func coldObservationSmoke(t *testing.T, protocol string, wrongAudience, cautious bool) {
	t.Helper()
	ip := localOffLinkIPv4(t).String()
	a, book := recordTestService(t, protocol)
	observer, observerBook := recordTestService(t, protocol)
	observer.opts.Records = &incomingBookFixture{Book: observerBook, allowed: a.opts.Identity.NostrPublicKey().Hex()}
	permission := lighthouse.NewSession()
	t.Cleanup(permission.Close)
	if err := permission.Enable(t.Context(), lighthouse.Observation, true); err != nil {
		t.Fatal(err)
	}
	observer.opts.Lighthouse, observer.opts.AllowWAN = permission, func() bool { return true }
	var received atomic.Int32
	observer.opts.Receive = func(_ context.Context, _ string, body []byte) error {
		if string(body) != "cold Beacon" {
			t.Error("unexpected application payload", string(body))
		}
		received.Add(1)
		return nil
	}
	startTestService(t, observer)
	address := listenWANTestAddress(t, observer, protocol, ip)
	a.opts.AllowWAN, a.opts.AllowOutbound = func() bool { return false }, func() bool { return !cautious }
	a.opts.AllowMailbox = func() bool { return cautious }
	suffix := "tcp/0"
	if protocol == "quic-v1" {
		suffix = "udp/0/quic-v1"
	}
	a.listenForTest = append(a.listenForTest, ma.StringCast(fmt.Sprintf("/ip4/%s/%s", ip, suffix)))
	prefix := netip.PrefixFrom(netip.MustParseAddr(ip), 32).String()
	if wrongAudience {
		prefix = "198.51.100.0/24"
	}
	roles := []string{lighthouse.Observation}
	if wrongAudience {
		roles = []string{lighthouse.Mailbox, lighthouse.Observation, lighthouse.Relay, lighthouse.Rendezvous}
	}
	now := time.Now()
	manifest := addressbook.SeedManifest{Version: 3, ID: "cold-observation", Name: "Approved cold observer", IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix(), ReachFrom: []string{prefix}, Entries: []addressbook.SeedEntry{{PublicKey: observer.opts.Identity.NostrPublicKey().Hex(), PeerID: observer.opts.Identity.PeerID().String(), Addresses: []string{address}, Roles: roles, ReachScope: "domestic"}}}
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
	if wrongAudience {
		var source *peerSocketSource
		for source == nil || source.native.Load() == nil {
			for _, conn := range a.scope.h.Network().ConnsToPeer(observer.opts.Identity.PeerID()) {
				source = a.scope.gater.establishedNativeSource(conn.RemoteMultiaddr(), conn.LocalMultiaddr())
			}
			if time.Now().After(deadline) {
				t.Fatal("bounded observation connection never opened", a.DialSnapshot())
			}
			time.Sleep(time.Millisecond)
		}
		if source.bootstrap == nil || source.bootstrap.confirmed.Load() {
			t.Fatal("wrong audience escaped observation phase")
		}
		if end, ok := source.bootstrap.ctx.Deadline(); !ok || end.After(now.Add(requestTimeout+time.Second)) {
			t.Fatal("observation window was not bounded", end, ok)
		}
		conn := source.native.Load().conn
		if a.scope.gater.permitsRoute(conn.RemoteMultiaddr(), conn.LocalMultiaddr()) || a.scope.gater.privateConnectionAllowed(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr()) || a.scope.gater.mailboxPeer(conn.RemotePeer()) || a.scope.gater.rendezvousPeer(conn.RemotePeer()) {
			t.Fatal("observation phase granted an application/role path")
		}
		claimed, err := addressbook.Sign(t.Context(), observer.opts.Identity, addressbook.Record{PublicKey: observer.opts.Identity.NostrPublicKey().Hex(), PeerID: observer.opts.Identity.PeerID().String(), Addresses: []string{address}, Roles: roles, IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix()}, now)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := book.Import(t.Context(), claimed, now); err != nil {
			t.Fatal(err)
		}
		if _, _, err := a.mailboxConnection(t.Context(), a.scope, observer.opts.Identity.NostrPublicKey().Hex()); err == nil {
			t.Fatal("cached signed role bypassed observation-only admission")
		}
		if _, err := a.scope.exchange.exchange(t.Context(), observer.opts.Identity.PeerID(), 0); err == nil {
			t.Fatal("unqualified observer exchanged application records")
		}
		for _, family := range []string{"", "beacon", "internet"} {
			if err := a.SendVia(t.Context(), family, observer.opts.Identity.NostrPublicKey().Hex(), []byte("must not leave")); err == nil {
				t.Fatal("unqualified observer carried a private payload", family)
			}
		}
		if len(a.Peers()) != 0 || len(a.PrivatePeerFamilies(time.Minute)) != 0 || a.ReachSnapshot().State == reach.Country || received.Load() != 0 || a.RecordSnapshot().Completed != 0 {
			t.Fatal("unqualified observer created positive application evidence", a.Peers(), a.ReachSnapshot())
		}
	} else {
		for a.ReachSnapshot().State != reach.Country {
			if time.Now().After(deadline) {
				t.Fatal("Beacon-only startup did not qualify its actual observer", a.ReachSnapshot(), a.DialSnapshot())
			}
			time.Sleep(time.Millisecond)
		}
		var local []byte
		for {
			local, err = a.LocalRecord(t.Context())
			if err == nil {
				info, _, _, _ := recordIntroduction(local, time.Now())
				found := false
				for _, candidate := range info.Addrs {
					value, _ := candidate.ValueForProtocol(ma.P_IP4)
					found = found || value == ip
				}
				if found {
					break
				}
			}
			if time.Now().After(deadline) {
				t.Fatal("trusted owned candidate missing from actual self publication", err)
			}
			time.Sleep(time.Millisecond)
		}
		if _, err := observerBook.Import(t.Context(), local, time.Now()); err != nil {
			t.Fatal(err)
		}
		if err := observer.refreshIngress(t.Context(), observer.scope, [][]byte{local}, time.Now()); err != nil {
			t.Fatal(err)
		}
		for _, conn := range observer.scope.h.Network().ConnsToPeer(a.opts.Identity.PeerID()) {
			if !observer.scope.gater.privateReceptionAllowed(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr()) {
				info, _, _, _ := recordIntroduction(local, time.Now())
				t.Fatal("cold self record cannot authorize its actual signed source", info.Addrs, conn.RemoteMultiaddr())
			}
		}
		err = a.SendVia(t.Context(), "beacon", observer.opts.Identity.NostrPublicKey().Hex(), []byte("cold Beacon"))
		if cautious {
			if err == nil || received.Load() != 0 || len(a.PrivatePeerFamilies(time.Minute)) != 0 {
				t.Fatal("cautious observation granted private delivery", err)
			}
		} else if err != nil {
			t.Fatal("cold Beacon delivery failed", err)
		}
		if err := a.SendVia(t.Context(), "internet", observer.opts.Identity.NostrPublicKey().Hex(), []byte("wrong lane")); err == nil {
			t.Fatal("cold observer became an Internet delivery lane")
		}
		want := int32(1)
		if cautious {
			want = 0
		}
		if received.Load() != want || a.InternetConnectionCount() != 0 {
			t.Fatal("cold delivery lost its family or duplicated", received.Load(), a.InternetConnectionCount())
		}
	}
	if counts := a.DialSnapshot().Counts; counts.ApprovedSeed != 1 || counts.SignedRecord != 0 || counts.Explicit != 0 || counts.LANDiscovery != 0 {
		t.Fatal("cold startup invented dial authority", counts)
	}
	if _, err := book.SetSeedEnabled(t.Context(), review.Key, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for a.opts.Connections.Snapshot().Total != 0 {
		if time.Now().After(deadline) {
			t.Fatal("withdrawn cold observer did not join native cleanup", a.opts.Connections.Snapshot())
		}
		time.Sleep(time.Millisecond)
	}
}
