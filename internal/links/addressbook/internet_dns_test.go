package addressbook

import (
	"context"
	"net/netip"
	"path/filepath"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
)

func internetDNSFixture(t *testing.T, endpoints ...string) (*Book, InternetSeedRoute, *InternetReservation) {
	t.Helper()
	m, curator, _ := seedFixture(t)
	m.Version = 2
	m.Entries = []SeedEntry{}
	m.InternetEndpoints = []string{"wss://approved.example/inbox/"}
	if len(endpoints) > 0 {
		m.InternetEndpoints = endpoints
	}
	wire, err := CreateSeedBundle(t.Context(), curator, m, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	review, err := ReviewSeedBundle(wire, recordTime)
	if err != nil {
		t.Fatal(err)
	}
	book, err := Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), testIdentity(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = book.Close() })
	if _, err := book.ImportSeedBundle(t.Context(), wire, review.Digest, recordTime); err != nil {
		t.Fatal(err)
	}
	routes, err := book.InternetSeedRoutes(t.Context(), recordTime)
	if err != nil || len(routes) != 1 {
		t.Fatal("route unavailable", err)
	}
	reservation, err := book.ReserveInternetDial(t.Context(), routes[0], recordTime)
	if err != nil || !reservation.Granted() {
		t.Fatal("retry unavailable", err)
	}
	return book, routes[0], reservation
}

func TestInternetDNSIsBoundToSourceRetryHostnameAndSocketBudget(t *testing.T) {
	book, route, reservation := internetDNSFixture(t)
	server := netip.MustParseAddrPort("203.0.113.53:53")
	for _, host := range []string{"other.example.", "approved.example", "approved.example.evil."} {
		if _, cancel, err := book.AuthorizeInternetDNSFor(t.Context(), t.Context(), reservation, host, "udp", server, recordTime); err == nil {
			cancel()
			t.Fatal("DNS authority widened", host)
		}
	}
	if _, cancel, err := book.AuthorizeInternetDNSFor(t.Context(), t.Context(), reservation, "approved.example.", "quic", server, recordTime); err == nil {
		cancel()
		t.Fatal("DNS transport widened")
	}
	copyReservation := *reservation
	for index := range policy.Internet().DNSSockets {
		current := reservation
		if index%2 == 0 {
			current = &copyReservation
		}
		lease, cancel, err := book.AuthorizeInternetDNSFor(t.Context(), t.Context(), current, "approved.example.", "udp", server, recordTime)
		if err != nil {
			t.Fatal("DNS admission refused", index, err)
		}
		cancel()
		if lease.Err() == nil {
			t.Fatal("DNS cleanup failed")
		}
	}
	if _, cancel, err := book.AuthorizeInternetDNSFor(t.Context(), t.Context(), reservation, "approved.example.", "tcp", server, recordTime); err == nil {
		cancel()
		t.Fatal("DNS quota reset by reservation copy")
	}
	state, err := book.WANBudget(t.Context(), recordTime)
	if err != nil || state.AdmittedHour != 1 {
		t.Fatal("DNS destination not charged", state, err)
	}
	permit, err := book.GrantInternetDestination(t.Context(), reservation, netip.MustParseAddr("203.0.113.8"), recordTime)
	if err != nil {
		t.Fatal(err)
	}
	if _, cancel, err := book.AuthorizeInternetDNSFor(t.Context(), t.Context(), reservation, "approved.example.", "udp", server, recordTime); err == nil {
		cancel()
		t.Fatal("DNS continued after endpoint selection")
	}
	op, cancelOperation := context.WithCancel(t.Context())
	lease, cancel, err := book.ConsumeInternetPermitFor(op, t.Context(), permit, route.URL, netip.MustParseAddr("203.0.113.8"), recordTime)
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()
	cancelOperation()
	if lease.Err() != nil {
		t.Fatal("short database operation cancelled socket lifetime")
	}
	if _, err := book.SetSeedEnabled(t.Context(), route.ListKey, false, recordTime); err != nil {
		t.Fatal(err)
	}
	select {
	case <-lease.Done():
	case <-time.After(time.Second):
		t.Fatal("source revocation did not cancel socket lifetime")
	}
}

func TestInternetDNSRefusesExpiredOrRevokedPlansAndLiteralIPResolution(t *testing.T) {
	book, route, reservation := internetDNSFixture(t)
	server := netip.MustParseAddrPort("127.0.0.1:53")
	if _, cancel, err := book.AuthorizeInternetDNSFor(t.Context(), t.Context(), reservation, "approved.example.", "udp", server, recordTime.Add(10*time.Second)); err == nil {
		cancel()
		t.Fatal("expired reservation resolved")
	}
	op, cancelOperation := context.WithCancel(t.Context())
	cancelOperation()
	if _, cancel, err := book.AuthorizeInternetSeedRouteFor(op, t.Context(), route, recordTime); err == nil {
		cancel()
		t.Fatal("cancelled operation validated source")
	}
	if _, err := book.SetSeedEnabled(t.Context(), route.ListKey, false, recordTime); err != nil {
		t.Fatal(err)
	}
	if _, cancel, err := book.AuthorizeInternetDNSFor(t.Context(), t.Context(), reservation, "approved.example.", "udp", server, recordTime); err == nil {
		cancel()
		t.Fatal("revoked source resolved")
	}
	literal, _, numeric := internetDNSFixture(t, "wss://127.0.0.1/inbox")
	if _, cancel, err := literal.AuthorizeInternetDNSFor(t.Context(), t.Context(), numeric, "127.0.0.1.", "udp", server, recordTime); err == nil {
		cancel()
		t.Fatal("literal IP gained DNS authority")
	}
}
