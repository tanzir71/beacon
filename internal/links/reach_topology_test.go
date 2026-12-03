package links

import (
	"fmt"
	"net"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	ma "github.com/multiformats/go-multiaddr"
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
			a.opts.AllowOutbound, b.opts.AllowOutbound = allowed.Load, func() bool { return false }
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
			family := "beacon"
			if scope.flag == "abroad" {
				family = "internet"
			}
			if peers := a.PrivatePeerFamilies(time.Minute); len(peers) != 1 || peers[0].Family != family {
				t.Fatal("live topology did not classify the delivery family", peers)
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

func TestFilteredReachRequiresActualIntroducedFailuresAndTCP443Answer(t *testing.T) {
	ip := localOffLinkIPv4(t).String()
	a, book := recordTestService(t, "tcp")
	b, _ := recordTestService(t, "tcp")
	permission := lighthouse.NewSession()
	t.Cleanup(permission.Close)
	if err := permission.Enable(t.Context(), lighthouse.Observation, true); err != nil {
		t.Fatal(err)
	}
	a.opts.AllowWAN, b.opts.AllowWAN = func() bool { return true }, func() bool { return true }
	a.opts.AllowOutbound, b.opts.AllowOutbound = func() bool { return true }, func() bool { return false }
	a.observationPrivateForTest = true
	b.opts.Lighthouse = permission
	startTestService(t, b)
	address443 := ma.StringCast(fmt.Sprintf("/ip4/%s/tcp/443", ip))
	if err := b.scope.h.Network().Listen(address443); err != nil {
		t.Skipf("isolated fixture requires its own local TCP 443 listener: %v", err)
	}
	// Keep a real UDP socket silent: the SDK must send admitted QUIC packets
	// and wait for its existing three-second timeout. A separately verified
	// closed TCP port sorts before 443 under the unchanged production ranker.
	udp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(ip)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = udp.Close() })
	closed, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.ParseIP(ip), Port: 20001})
	if err != nil {
		t.Skipf("isolated fixture requires its own closed TCP port: %v", err)
	}
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	suffix := "/p2p/" + b.opts.Identity.PeerID().String()
	now := time.Now()
	manifest := addressbook.SeedManifest{Version: 3, ID: "native-filtered", Name: "Introduced lighthouse", IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix(), ReachFrom: []string{netip.PrefixFrom(netip.MustParseAddr(ip), 32).String()}, Entries: []addressbook.SeedEntry{{PublicKey: b.opts.Identity.NostrPublicKey().Hex(), PeerID: b.opts.Identity.PeerID().String(), Addresses: []string{fmt.Sprintf("/ip4/%s/udp/%d/quic-v1%s", ip, udp.LocalAddr().(*net.UDPAddr).Port, suffix), fmt.Sprintf("/ip4/%s/tcp/20001%s", ip, suffix), address443.String() + suffix}, Roles: []string{lighthouse.Observation}, ReachScope: "domestic"}}}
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
	deadline := time.Now().Add(requestTimeout)
	var answer reach.Snapshot
	for {
		answer = a.ReachSnapshot()
		if answer.State == reach.Filtered {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("actual alternate failures plus TCP 443 answer not classified", answer, a.scope.gater.reachFailureSnapshot(time.Now()), a.DialSnapshot())
		}
		time.Sleep(time.Millisecond)
	}
	if len(answer.Evidence) != 3 || a.DialSnapshot().Counts.ApprovedSeed != 3 {
		t.Fatal("filtering used absent paths or extra dials", answer, a.DialSnapshot())
	}
	for _, evidence := range answer.Evidence {
		if evidence.Source != reach.Lighthouse || evidence.Scope != reach.Domestic || evidence.Answered != (evidence.Transport == reach.TCP443) {
			t.Fatal("filtering lost actual protocol outcomes", answer)
		}
	}
	if later := a.ReachSnapshot(); later.ValidUntil != answer.ValidUntil {
		t.Fatal("reading renewed failed attempt age", answer, later)
	}
	if _, err := book.SetSeedEnabled(t.Context(), review.Key, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := a.ReachSnapshot(); got.State == reach.Filtered || len(a.scope.gater.reachFailureSnapshot(time.Now())) != 0 {
		t.Fatal("source withdrawal retained failed attempt evidence", got)
	}
}
