package links

import (
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
	"github.com/tanzir71/beacon/internal/links/reach"
)

// One real TCP/Noise/Identify/Beacon route for each newly connected positive
// classification. Private observations are allowed only by the existing isolated
// fixture flag; no event, connection, timestamp or reducer input is fabricated.
func TestReachUsesCurrentApprovedLighthouseTopologyOnActualAnswers(t *testing.T) {
	ip := localOffLinkIPv4(t).String()
	for _, scope := range []struct {
		flag  string
		state reach.State
	}{{"domestic", reach.Country}, {"own_network", reach.ISP}, {"abroad", reach.Internet}} {
		t.Run(scope.flag, func(t *testing.T) {
			a, book := recordTestService(t, "tcp")
			b, _ := recordTestService(t, "tcp")
			permission := lighthouse.NewSession()
			t.Cleanup(permission.Close)
			if err := permission.Enable(t.Context(), lighthouse.Observation, true); err != nil {
				t.Fatal(err)
			}
			var allowed atomic.Bool
			allowed.Store(true)
			a.opts.AllowWAN, b.opts.AllowWAN = allowed.Load, func() bool { return true }
			a.opts.AllowOutbound, b.opts.AllowOutbound = func() bool { return false }, func() bool { return false }
			a.observationPrivateForTest = true
			b.opts.Lighthouse = permission
			startTestService(t, b)
			address := listenWANTestAddress(t, b, "tcp", ip)
			now := time.Now()
			manifest := addressbook.SeedManifest{Version: 3, ID: "native-topology", Name: "Introduced lighthouse", IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix(), ReachFrom: []string{netip.PrefixFrom(netip.MustParseAddr(ip), 32).String()}, Entries: []addressbook.SeedEntry{{PublicKey: b.opts.Identity.NostrPublicKey().Hex(), PeerID: b.opts.Identity.PeerID().String(), Addresses: []string{address}, Roles: []string{lighthouse.Observation}, ReachScope: scope.flag}}}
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
			stop, _ := startTestService(t, a)
			deadline := time.Now().Add(5 * time.Second)
			var answer reach.Snapshot
			for {
				answer = a.ReachSnapshot()
				if answer.State == scope.state {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("actual introduced Identify/Beacon answer not classified", answer, a.ObservationSnapshot(), a.DialSnapshot())
				}
				time.Sleep(time.Millisecond)
			}
			if len(answer.Evidence) != 1 || answer.Evidence[0].Source != reach.Lighthouse || answer.Evidence[0].Scope != reach.Scope(scope.flag) || answer.Evidence[0].Transport != reach.TCP {
				t.Fatal("classified evidence lost actual endpoint or answer", answer)
			}
			if counts := a.DialSnapshot().Counts; counts.ApprovedSeed != 1 {
				t.Fatal("classification added an unintroduced dial", counts)
			}
			if later := a.ReachSnapshot(); later.Evidence[0].At != answer.Evidence[0].At {
				t.Fatal("reading reach renewed protocol evidence", answer, later)
			}
			// Policy is checked synchronously at snapshot time, before the
			// policy worker necessarily closes and joins the actual socket.
			allowed.Store(false)
			if got := a.ReachSnapshot(); got.State == scope.state || len(got.Evidence) != 0 {
				t.Fatal("policy-withdrawn connection remained evidence", got)
			}
			if _, err := book.SetSeedEnabled(t.Context(), review.Key, false, time.Now()); err != nil {
				t.Fatal(err)
			}
			allowed.Store(true)
			if got := a.ReachSnapshot(); got.State == scope.state {
				t.Fatal("revoked curator topology survived", got)
			}
			stop()
		})
	}
}
