package addressbook

import (
	"net/netip"
	"path/filepath"
	"strings"
	"testing"

	ma "github.com/multiformats/go-multiaddr"
)

func TestSignedCircuitReachBindsDestinationAndExactHop(t *testing.T) {
	m, curator, observer := seedFixture(t)
	m.Version, m.ReachFrom = 3, []string{"198.51.100.0/24"}
	m.Entries[0].Roles, m.Entries[0].ReachScope = []string{"observation"}, "domestic"
	observing := ma.StringCast(strings.TrimSuffix(m.Entries[0].Addresses[0], "/p2p/"+observer.PeerID().String()))
	address := observing.Encapsulate(ma.StringCast("/p2p/" + observer.PeerID().String() + "/p2p-circuit"))
	m.Entries = append(m.Entries, SeedEntry{PublicKey: curator.NostrPublicKey().Hex(), PeerID: curator.PeerID().String(), Addresses: []string{address.String() + "/p2p/" + curator.PeerID().String()}, Roles: []string{"rendezvous"}, ReachScope: "domestic"})
	wire, err := CreateSeedBundle(t.Context(), curator, m, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	review, err := ReviewSeedBundle(wire, recordTime)
	if err != nil {
		t.Fatal(err)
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
	if err != nil || len(routes) != 2 {
		t.Fatal("approved circuit metadata missing", err)
	}
	authority := routes[0].ReachAuthority(recordTime)
	public, id, audience := curator.NostrPublicKey().Hex(), curator.PeerID().String(), netip.MustParseAddr("198.51.100.5")
	if scope, until := authority.ClassifyCircuit(public, id, address, observer.NostrPublicKey().Hex(), observing, audience, recordTime); scope != "domestic" || until.Unix() != m.ExpiresAt {
		t.Fatal("exact circuit scope missing", scope, until)
	}
	for _, check := range []struct {
		public, id string
		route      ma.Multiaddr
		audience   netip.Addr
	}{
		{observer.NostrPublicKey().Hex(), id, address, audience},
		{public, observer.PeerID().String(), address, audience},
		{public, id, observing, audience},
		{public, id, ma.StringCast("/ip4/192.168.1.8/tcp/4002/p2p/" + observer.PeerID().String() + "/p2p-circuit"), audience},
		{public, id, address, netip.MustParseAddr("203.0.113.5")},
	} {
		if scope, _ := authority.ClassifyCircuit(check.public, check.id, check.route, observer.NostrPublicKey().Hex(), observing, check.audience, recordTime); scope != "" {
			t.Fatal("unbound circuit scope accepted", check, scope)
		}
	}
	if _, err := book.SetSeedEnabled(t.Context(), review.Key, false, recordTime); err != nil {
		t.Fatal(err)
	}
	if scope, _ := authority.ClassifyCircuit(public, id, address, observer.NostrPublicKey().Hex(), observing, audience, recordTime); scope != "" {
		t.Fatal("withdrawn circuit scope survived", scope)
	}
}
