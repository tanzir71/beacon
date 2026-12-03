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
)

func TestBeaconOnlyObservationCallbackSmoke(t *testing.T) {
	for _, protocol := range []string{"tcp", "quic-v1", "cautious"} {
		t.Run(protocol, func(t *testing.T) {
			cautious := protocol == "cautious"
			if cautious {
				protocol = "tcp"
			}
			ip := localOffLinkIPv4(t).String()
			client, book := recordTestService(t, protocol)
			server, serverBook := recordTestService(t, protocol)
			permission := lighthouse.NewSession()
			t.Cleanup(permission.Close)
			if err := permission.Enable(t.Context(), lighthouse.Observation, true); err != nil {
				t.Fatal(err)
			}
			server.opts.Lighthouse = permission
			server.opts.AllowWAN, client.opts.AllowWAN = func() bool { return false }, func() bool { return false }
			client.opts.AllowOutbound, client.opts.AllowMailbox = func() bool { return !cautious }, func() bool { return cautious }
			var received atomic.Int32
			server.opts.Receive = func(context.Context, string, []byte) error { received.Add(1); return nil }
			startTestService(t, server)
			address := listenWANTestAddress(t, server, protocol, ip)
			suffix := "tcp/0"
			if protocol == "quic-v1" {
				suffix = "udp/0/quic-v1"
			}
			client.listenForTest = []ma.Multiaddr{ma.StringCast(fmt.Sprintf("/ip4/%s/%s", ip, suffix))}
			now := time.Now()
			manifest := addressbook.SeedManifest{Version: 3, ID: "beacon-observation", Name: "Approved Beacon observer", IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix(), ReachFrom: []string{netip.PrefixFrom(netip.MustParseAddr(ip), 32).String()}, Entries: []addressbook.SeedEntry{{PublicKey: server.opts.Identity.NostrPublicKey().Hex(), PeerID: server.opts.Identity.PeerID().String(), Addresses: []string{address}, Roles: []string{lighthouse.Observation}, ReachScope: "domestic"}}}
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
			startTestService(t, client)
			deadline := time.Now().Add(12 * time.Second)
			for client.ObservationSnapshot().State != "reachable" {
				if time.Now().After(deadline) {
					t.Fatal("Beacon-only signed callback did not verify", client.ObservationSnapshot(), client.RecordSnapshot(), server.RecordSnapshot(), client.DialSnapshot())
				}
				time.Sleep(5 * time.Millisecond)
			}
			state := client.ObservationSnapshot()
			if state.Observer != server.opts.Identity.NostrPublicKey().Hex() || state.Address == "" || state.ValidUntil <= state.CheckedAt {
				t.Fatal("callback reported unowned evidence", state)
			}
			if counts := client.DialSnapshot().Counts; counts.ApprovedSeed != 1 || counts.SignedRecord != 0 || counts.Explicit != 0 {
				t.Fatal("callback invented a client dial", counts)
			}
			if budget, err := serverBook.WANBudget(t.Context(), time.Now()); err != nil || budget.AdmittedHour != 1 {
				t.Fatal("callback bypassed shared signed destination admission", budget, err)
			}
			if err := client.SendVia(t.Context(), "beacon", server.opts.Identity.NostrPublicKey().Hex(), []byte("public role is not personal consent")); err == nil || received.Load() != 0 {
				t.Fatal("observation serving granted private reception", err, received.Load())
			}
			for client.opts.Connections.Snapshot().Total != 1 || client.InternetConnectionCount() != 0 {
				if time.Now().After(deadline) {
					t.Fatal("callback lifetime/accounting did not join", client.opts.Connections.Snapshot(), client.InternetConnectionCount())
				}
				time.Sleep(time.Millisecond)
			}
			permission.Close()
			cleanupDeadline := time.Now().Add(5 * time.Second)
			for server.opts.Connections.Snapshot().Total != 0 || len(server.scope.observation.dialer.Host.Network().Conns()) != 0 {
				if time.Now().After(cleanupDeadline) {
					t.Fatal("withdrawn public role retained its owned native sources", server.opts.Connections.Snapshot())
				}
				time.Sleep(time.Millisecond)
			}
			if server.scope.gater.publicObservation() {
				t.Fatal("withdrawn observation grant remained active")
			}
			if after := client.ObservationSnapshot(); after.CheckedAt > state.CheckedAt {
				t.Fatal("retired server renewed positive callback evidence", after)
			}
			if _, err := book.SetSeedEnabled(t.Context(), review.Key, false, time.Now()); err != nil {
				t.Fatal(err)
			}
			for client.opts.Connections.Snapshot().Total != 0 {
				if time.Now().After(cleanupDeadline) {
					t.Fatal("withdrawn client approval retained native sources")
				}
				time.Sleep(time.Millisecond)
			}
			if state := client.ObservationSnapshot(); state.State == "reachable" {
				t.Fatal("withdrawn observer kept positive callback evidence", state)
			}
		})
	}
}
