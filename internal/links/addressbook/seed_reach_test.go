package addressbook

import (
	"encoding/json"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	ma "github.com/multiformats/go-multiaddr"
)

func TestSignedSeedReachIsAudienceBoundExactAndRevocable(t *testing.T) {
	m, curator, target := seedFixture(t)
	m.Version, m.ReachFrom = 3, []string{"198.51.100.0/24"}
	m.Entries[0].ReachScope, m.Entries[0].Roles = "domestic", []string{"observation"}
	wire, err := CreateSeedBundle(t.Context(), curator, m, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	review, err := ReviewSeedBundle(wire, recordTime)
	if err != nil || !review.Valid || !slices.Equal(review.ReachFrom, m.ReachFrom) || review.Entries[0].ReachScope != "domestic" {
		t.Fatal("signed review hid topology", review, err)
	}
	book, err := Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), curator)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = book.Close() })
	if _, err := book.ImportSeedBundle(t.Context(), wire, review.Digest, recordTime); err != nil {
		t.Fatal(err)
	}
	routes, err := book.SeedRoutes(t.Context(), recordTime)
	if err != nil || len(routes) != 1 {
		t.Fatal("approved route missing", err)
	}
	route := routes[0]
	authority := route.ReachAuthority(recordTime)
	epoch := authority.Context(recordTime)
	if epoch == nil || epoch.Err() != nil {
		t.Fatal("verified metadata lacks its live approval epoch")
	}
	address := ma.StringCast(strings.TrimSuffix(m.Entries[0].Addresses[0], "/p2p/"+target.PeerID().String()))
	public, audience := target.NostrPublicKey().Hex(), netip.MustParseAddr("198.51.100.5")
	if epoch, until := authority.ObservationBootstrap(review.Key, review.Digest, public, address, recordTime); epoch == nil || until.Unix() != m.ExpiresAt {
		t.Fatal("exact approved observer cannot bootstrap")
	}
	if epoch, _ := authority.ObservationBootstrap(review.Key, "another approval", public, address, recordTime); epoch != nil {
		t.Fatal("another approval borrowed observation bootstrap")
	}
	if got, until := authority.Classify(public, address, public, address, audience, recordTime); got != "domestic" || until.Unix() != m.ExpiresAt {
		t.Fatal("exact approved topology missing", got, until)
	}
	targetIP := netip.MustParseAddr("192.168.1.8")
	if got, _ := authority.ClassifyPeerIP(public, target.PeerID().String(), targetIP, public, address, audience, recordTime); got != "domestic" {
		t.Fatal("introduced incoming identity/IP topology missing", got)
	}
	for _, check := range []struct {
		public, peer string
		ip           netip.Addr
	}{
		{curator.NostrPublicKey().Hex(), target.PeerID().String(), targetIP},
		{public, curator.PeerID().String(), targetIP},
		{public, target.PeerID().String(), netip.MustParseAddr("192.168.1.9")},
	} {
		if got, _ := authority.ClassifyPeerIP(check.public, check.peer, check.ip, public, address, audience, recordTime); got != "" {
			t.Fatal("incoming topology accepted a different identity/IP", check, got)
		}
	}
	for _, check := range []struct {
		target, observer string
		address          ma.Multiaddr
		ip               netip.Addr
	}{
		{public, public, address, netip.MustParseAddr("203.0.113.5")},
		{curator.NostrPublicKey().Hex(), public, address, audience},
		{public, curator.NostrPublicKey().Hex(), address, audience},
		{public, public, ma.StringCast("/ip4/192.168.1.8/tcp/4002"), audience},
	} {
		if got, _ := authority.Classify(check.target, check.address, check.observer, address, check.ip, recordTime); got != "" {
			t.Fatal("unbound topology accepted", check, got)
		}
	}
	route.Entry.ReachScope = "abroad"
	if route.ReachAuthority(recordTime) != nil || (SeedRoute{Entry: route.Entry, ListKey: route.ListKey, Digest: route.Digest, ExpiresAt: route.ExpiresAt}).ReachAuthority(recordTime) != nil {
		t.Fatal("inspection copy manufactured scope authority")
	}
	if got, _ := authority.Classify(public, address, public, address, audience, time.Unix(m.ExpiresAt, 0)); got != "" {
		t.Fatal("expired topology survived", got)
	}
	var edited SeedBundle
	if err := json.Unmarshal(wire, &edited); err != nil {
		t.Fatal(err)
	}
	edited.Manifest.ReachFrom = []string{"203.0.113.0/24"}
	changed, _ := json.Marshal(edited)
	if got, err := ReviewSeedBundle(changed, recordTime); err != nil || got.Valid || got.Signers[0].Verified {
		t.Fatal("audience edit retained signature", got, err)
	}
	if _, err := book.SetSeedEnabled(t.Context(), review.Key, false, recordTime); err != nil {
		t.Fatal(err)
	}
	if epoch.Err() == nil || authority.Context(recordTime) != nil {
		t.Fatal("metadata exposed a stale approval epoch")
	}
	if epoch, _ := authority.ObservationBootstrap(review.Key, review.Digest, public, address, recordTime); epoch != nil {
		t.Fatal("withdrawn observer kept bootstrap permission")
	}
	if got, _ := authority.Classify(public, address, public, address, audience, recordTime); got != "" || routes[0].ReachAuthority(recordTime) != nil {
		t.Fatal("withdrawn source retained topology", got)
	}
	if got, _ := authority.ClassifyPeerIP(public, target.PeerID().String(), targetIP, public, address, audience, recordTime); got != "" {
		t.Fatal("withdrawn source retained incoming topology", got)
	}
}

func TestSeedReachRefusesUnboundOrAmbiguousMetadata(t *testing.T) {
	m, curator, _ := seedFixture(t)
	m.Version, m.ReachFrom = 3, []string{"198.51.100.0/24"}
	m.Entries[0].ReachScope, m.Entries[0].Roles = "domestic", []string{"observation"}
	for _, mutate := range []func(*SeedManifest){
		func(m *SeedManifest) { m.Version = 1 },
		func(m *SeedManifest) { m.ReachFrom = nil },
		func(m *SeedManifest) { m.ReachFrom = []string{"0.0.0.0/0"} },
		func(m *SeedManifest) { m.ReachFrom = []string{"198.51.100.1/24"} },
		func(m *SeedManifest) { m.Entries[0].ReachScope = "lan" },
		func(m *SeedManifest) { m.Entries[0].Roles = []string{"relay"} },
	} {
		copy := m
		copy.Entries = slices.Clone(m.Entries)
		mutate(&copy)
		if _, err := CreateSeedBundle(t.Context(), curator, copy, recordTime); err == nil {
			t.Fatal("invalid topology was signed", copy)
		}
	}
}
