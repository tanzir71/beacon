package links

import (
	"context"
	"fmt"
	"io"
	"net/http"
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

type circuitTopologyBook struct {
	*heldNativeSeedBook
	incoming string
	upgrade  bool
}

func (b *circuitTopologyBook) ReserveDial(ctx context.Context, wire []byte, now time.Time) (*addressbook.DialReservation, error) {
	if _, ok := ctx.Value(holePunchAttemptKey{}).(*holePunchAttempt); b.upgrade && ok {
		return b.Book.ReserveDial(ctx, wire, now)
	}
	return nil, nil
}
func (b *circuitTopologyBook) IncomingAllowed(public string) bool { return public == b.incoming }

func TestTrustedBeaconCircuitDestinationSmoke(t *testing.T) {
	trustedBeaconCircuitSmoke(t, "tcp", false)
}

func TestBeaconOnlyDirectUpgradeSmoke(t *testing.T) {
	for _, protocol := range []string{"tcp", "quic-v1"} {
		t.Run(protocol, func(t *testing.T) { trustedBeaconCircuitSmoke(t, protocol, true) })
	}
}

func trustedBeaconCircuitSmoke(t *testing.T, protocol string, upgrade bool) {
	t.Helper()
	ip := localOffLinkIPv4(t).String()
	r, relayBook := recordTestService(t, "tcp")
	r.opts.Records = &relaySmokeBook{Book: relayBook}
	r.opts.AllowWAN = func() bool { return false }
	permission := lighthouse.NewSession()
	t.Cleanup(permission.Close)
	for _, role := range []string{lighthouse.Observation, lighthouse.Relay} {
		if err := permission.Enable(t.Context(), role, true); err != nil {
			t.Fatal(err)
		}
	}
	r.opts.Lighthouse = permission
	startTestService(t, r)
	relayAddress := listenWANTestAddress(t, r, "tcp", ip)
	waitLimit := 25 * time.Second
	if upgrade {
		// Include the production initial retry wait, without changing the
		// ten-second coordination operation or the persisted destination retry.
		waitLimit = 55 * time.Second
	}
	deadline := time.Now().Add(waitLimit)
	var clients []*Service
	wait := func(label string, ready func() bool) {
		t.Helper()
		for !ready() {
			for _, service := range clients {
				if !service.Ready() {
					t.Fatal(label, "client stopped", service.RecordSnapshot(), service.DialSnapshot())
				}
			}
			if time.Now().After(deadline) {
				for _, service := range clients {
					t.Log("client", service.ReachSnapshot(), service.RecordSnapshot(), service.DialSnapshot(), service.LighthouseSnapshot())
				}
				t.Fatal(label)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	var relayWire []byte
	wait("actual relay/observer publication missing", func() bool {
		relayWire, _ = r.LocalRecord(t.Context())
		record, err := addressbook.Verify(relayWire, time.Now())
		return err == nil && slices.Contains(record.Addresses, relayAddress) && slices.Contains(record.Roles, lighthouse.Observation) && slices.Contains(record.Roles, lighthouse.Relay)
	})
	a, bookA := recordTestService(t, protocol)
	b, bookB := recordTestService(t, protocol)
	books := []*circuitTopologyBook{
		{heldNativeSeedBook: &heldNativeSeedBook{Book: bookA, observer: r.opts.Identity.NostrPublicKey().Hex()}, incoming: b.opts.Identity.NostrPublicKey().Hex(), upgrade: upgrade},
		{heldNativeSeedBook: &heldNativeSeedBook{Book: bookB, observer: r.opts.Identity.NostrPublicKey().Hex()}, incoming: a.opts.Identity.NostrPublicKey().Hex(), upgrade: upgrade},
	}
	base, _ := ma.SplitLast(ma.StringCast(relayAddress))
	circuit := base.Encapsulate(ma.StringCast("/p2p/" + r.scope.localID.String() + "/p2p-circuit"))
	now := time.Now()
	manifest := addressbook.SeedManifest{Version: 3, ID: "domestic-circuits", Name: "Introduced circuit destinations", IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix(), ReachFrom: []string{netip.PrefixFrom(netip.MustParseAddr(ip), 32).String()}, Entries: []addressbook.SeedEntry{
		{PublicKey: r.opts.Identity.NostrPublicKey().Hex(), PeerID: r.scope.localID.String(), Addresses: []string{relayAddress}, Roles: []string{lighthouse.Observation, lighthouse.Relay}, ReachScope: "domestic"},
	}}
	for _, target := range []*Service{a, b} {
		manifest.Entries = append(manifest.Entries, addressbook.SeedEntry{PublicKey: target.opts.Identity.NostrPublicKey().Hex(), PeerID: target.opts.Identity.PeerID().String(), Addresses: []string{circuit.String() + "/p2p/" + target.opts.Identity.PeerID().String()}, Roles: []string{lighthouse.Rendezvous}, ReachScope: "domestic"})
	}
	var received, replies atomic.Int32
	b.opts.ReceiveVia = func(_ context.Context, family, public string, payload []byte) error {
		if family != "beacon" || public != a.opts.Identity.NostrPublicKey().Hex() || string(payload) != "domestic circuit" {
			t.Error("relayed payload/family changed", family, public, string(payload))
		}
		received.Add(1)
		return nil
	}
	a.opts.ReceiveVia = func(_ context.Context, family, public string, payload []byte) error {
		if family != "beacon" || public != b.opts.Identity.NostrPublicKey().Hex() || string(payload) != "circuit reply" {
			t.Error("relayed reply/family changed", family, public, string(payload))
		}
		replies.Add(1)
		return nil
	}
	b.opts.ServePeerHTTP = func(_ context.Context, public string, w http.ResponseWriter, _ *http.Request) {
		if public != a.opts.Identity.NostrPublicKey().Hex() {
			t.Error("HTTP lost secured circuit identity", public)
		}
		_, _ = io.WriteString(w, "circuit site")
	}
	for index, service := range []*Service{a, b} {
		service.opts.Records = books[index]
		service.opts.AllowWAN, service.opts.AllowOutbound = func() bool { return false }, func() bool { return true }
		suffix := "tcp/0"
		if protocol == "quic-v1" {
			suffix = "udp/0/quic-v1"
		}
		service.listenForTest = []ma.Multiaddr{ma.StringCast(fmt.Sprintf("/ip4/%s/%s", ip, suffix))}
		if _, err := books[index].Import(t.Context(), relayWire, now); err != nil {
			t.Fatal(err)
		}
		startTestService(t, service)
		if upgrade {
			for _, address := range service.scope.h.Network().ListenAddresses() {
				if endpoint, _, valid := policy.DirectEndpoint(address); valid && endpoint.Addr().String() == ip {
					manifest.Entries[index+1].Addresses = append(manifest.Entries[index+1].Addresses, address.String()+"/p2p/"+service.scope.localID.String())
				}
			}
		}
	}
	clients = []*Service{a, b}
	seed, err := addressbook.CreateSeedBundle(t.Context(), testIdentity(t), manifest, now)
	if err != nil {
		t.Fatal(err)
	}
	review, err := addressbook.ReviewSeedBundle(seed, now)
	if err != nil {
		t.Fatal(err)
	}
	for index, book := range books {
		if _, err := book.ImportSeedBundle(t.Context(), seed, review.Digest, now); err != nil {
			t.Fatal(err)
		}
		clients[index].RefreshPolicy()
	}
	wait("Beacon-only relay reservation unavailable", func() bool {
		return a.ReachSnapshot().State == reach.Country && b.ReachSnapshot().State == reach.Country && a.scope.relayClient.publicationCandidate() != nil && b.scope.relayClient.publicationCandidate() != nil
	})
	var wires [2][]byte
	for index, service := range []*Service{a, b} {
		wanted := circuit.String() + "/p2p/" + service.scope.localID.String()
		wait("actual signed circuit publication missing", func() bool {
			wires[index], _ = service.LocalRecord(t.Context())
			record, err := addressbook.Verify(wires[index], time.Now())
			if err != nil || !slices.Contains(record.Addresses, wanted) {
				return false
			}
			for _, address := range manifest.Entries[index+1].Addresses {
				if !slices.Contains(record.Addresses, address) {
					return false
				}
			}
			return true
		})
	}
	if _, err := bookA.Import(t.Context(), wires[1], time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := bookB.Import(t.Context(), wires[0], time.Now()); err != nil {
		t.Fatal(err)
	}
	a.RefreshPolicy()
	b.RefreshPolicy()
	wait("session-approved incoming circuit source missing", func() bool {
		b.scope.gater.mu.Lock()
		defer b.scope.gater.mu.Unlock()
		source := b.scope.gater.incoming[a.scope.localID]
		return source != nil && source.personal && source.ctx.Err() == nil
	})
	receipt, err := bookA.ReserveDial(t.Context(), wires[1], time.Now())
	if err != nil || !receipt.Granted() {
		t.Fatal("current destination receipt missing", err)
	}
	info, _, _, err := recordIntroduction(wires[1], time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if upgrade {
		// A local fixture has no NAT to make the first direct attempt fail.
		// Admit only the signed circuit subset for the initial coordination path.
		info.Addrs = slices.DeleteFunc(info.Addrs, func(address ma.Multiaddr) bool {
			_, _, direct := policy.DirectEndpoint(address)
			return direct
		})
	}
	if err := a.introduceWithRecord(t.Context(), a.scope, info, false, wires[1], receipt); err != nil {
		t.Fatal("Beacon circuit was refused", err, a.DialSnapshot())
	}
	connections := a.scope.h.Network().ConnsToPeer(b.scope.localID)
	if len(connections) != 1 || !connections[0].Stat().Limited {
		t.Fatal("direct connection substituted for limited circuit", connections)
	}
	if err := a.SendVia(t.Context(), "beacon", b.opts.Identity.NostrPublicKey().Hex(), []byte("domestic circuit")); err != nil {
		t.Fatal(err)
	}
	if err := b.SendVia(t.Context(), "beacon", a.opts.Identity.NostrPublicKey().Hex(), []byte("circuit reply")); err != nil {
		t.Fatal("incoming Beacon circuit could not reply", err)
	}
	if err := a.SendVia(t.Context(), "internet", b.opts.Identity.NostrPublicKey().Hex(), []byte("wrong lane")); err == nil {
		t.Fatal("domestic circuit became an Internet lane")
	}
	proofSeen := false
	for _, evidence := range a.ReachSnapshot().Evidence {
		proofSeen = proofSeen || evidence.Target == b.opts.Identity.NostrPublicKey().Hex() && evidence.Source == reach.Lighthouse && evidence.Scope == reach.Domestic && evidence.Transport == reach.Circuit && evidence.Answered
	}
	if !proofSeen {
		t.Fatal("actual circuit answer lost its destination scope", a.ReachSnapshot())
	}
	request, err := http.NewRequest(http.MethodGet, "http://peer/example/", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := a.RoundTripSiteHTTP(t.Context(), b.opts.Identity.NostrPublicKey().Hex(), request)
	if err != nil {
		t.Fatal("limited HTTP circuit failed", err)
	}
	body, readErr := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if readErr != nil || response.StatusCode != http.StatusOK || string(body) != "circuit site" {
		t.Fatal("circuit HTTP response changed", response.StatusCode, string(body), readErr)
	}
	if received.Load() != 1 || replies.Load() != 1 || a.InternetConnectionCount() != 0 {
		t.Fatal("circuit lost family/accounting", received.Load(), replies.Load(), a.InternetConnectionCount())
	}
	for _, client := range []*Service{a, b} {
		for _, conn := range r.scope.h.Network().ConnsToPeer(client.scope.localID) {
			if r.scope.gater.privateReceptionAllowed(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr()) || r.scope.gater.privateConnectionAllowed(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr()) {
				t.Fatal("public role control granted personal traffic")
			}
		}
	}
	unknown := loopbackService(t, "tcp", nil)
	unknownWire := routeRecord(t, unknown, []string{circuit.String() + "/p2p/" + unknown.opts.Identity.PeerID().String()}, time.Now())
	if _, err := bookA.Import(t.Context(), unknownWire, time.Now()); err != nil {
		t.Fatal(err)
	}
	unknownReceipt, err := bookA.ReserveDial(t.Context(), unknownWire, time.Now())
	if err != nil || !unknownReceipt.Granted() {
		t.Fatal(err)
	}
	unknownInfo, _, _, err := recordIntroduction(unknownWire, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := a.introduceWithRecord(t.Context(), a.scope, unknownInfo, false, unknownWire, unknownReceipt); err == nil {
		t.Fatal("relay's domestic scope leaked to an unlisted destination")
	}
	if counts := a.DialSnapshot().Counts; counts.ApprovedSeed != 1 || counts.SignedRecord != 1 || counts.Explicit != 0 || counts.LANDiscovery != 0 {
		t.Fatal("circuit bypassed original source admission", counts)
	}
	if upgrade {
		wait("Beacon-only standard direct upgrade missing", func() bool {
			return a.LighthouseSnapshot().ConnectionUpgrades.Successful > 0 && b.LighthouseSnapshot().ConnectionUpgrades.Successful > 0 && hasDirectPeerConnection(a.scope.h, b.scope.localID) && hasDirectPeerConnection(b.scope.h, a.scope.localID)
		})
		for index, service := range clients {
			for _, conn := range service.scope.h.Network().ConnsToPeer(clients[1-index].scope.localID) {
				if conn.Stat().Limited {
					continue
				}
				if family := service.scope.gater.connectionFamily(conn.RemotePeer(), conn.RemoteMultiaddr(), conn.LocalMultiaddr()); family != "beacon" {
					t.Fatal("direct upgrade inherited relay geography", family, conn.RemoteMultiaddr())
				}
			}
		}
		if err := connections[0].Close(); err != nil {
			t.Fatal(err)
		}
		wait("direct source did not outlive coordination", func() bool {
			return a.LighthouseSnapshot().ConnectionUpgrades.Active == 0 && b.LighthouseSnapshot().ConnectionUpgrades.Active == 0 && hasDirectPeerConnection(a.scope.h, b.scope.localID) && hasDirectPeerConnection(b.scope.h, a.scope.localID)
		})
		if err := a.SendVia(t.Context(), "beacon", b.opts.Identity.NostrPublicKey().Hex(), []byte("domestic circuit")); err != nil || received.Load() != 2 {
			t.Fatal("independent direct source lost private delivery", err, received.Load())
		}
		retry, err := bookA.ReserveDial(t.Context(), wires[1], time.Now())
		if err != nil || retry == nil || retry.Granted() || !retry.NextAttempt().After(time.Now()) {
			t.Fatal("upgrade bypassed durable destination retry", retry, err)
		}
	}
	if _, err := bookA.SetSeedEnabled(t.Context(), review.Key, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	wait("withdrawn topology/relay source did not retire actual circuit", func() bool {
		return connections[0].IsClosed() && a.opts.Connections.Snapshot().Total == 0 && a.LighthouseSnapshot().RelayClient.Circuits == 0
	})
}
