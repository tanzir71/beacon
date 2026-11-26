package internet

import (
	"crypto/x509"
	"testing"

	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/policy"
)

// NewFixtureTransport exists only in the test package variant, including external
// composition tests. It is absent from every application build and configuration.
func NewFixtureTransport(sources Sources, connections *policy.ConnectionBudget, traffic *policy.TrafficBudget, roots *x509.CertPool, allowed func() bool) *Transport {
	transport := New(sources, connections, traffic, allowed)
	transport.allowLocal, transport.roots = true, roots
	return transport
}

// ApprovedFixtureRoute uses the real signed approval/book boundary in tests.
func ApprovedFixtureRoute(t *testing.T, endpoint string) (*addressbook.Book, addressbook.InternetSeedRoute) {
	return approvedRoute(t, endpoint)
}

// ApprovedFixtureRoutes supplies one real reviewed signed list for composition.
func ApprovedFixtureRoutes(t *testing.T, endpoints ...string) (*addressbook.Book, []addressbook.InternetSeedRoute) {
	return approvedRoutes(t, endpoints...)
}
