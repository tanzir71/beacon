//go:build darwin

package internet

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
)

// Run only on a real Mac. The positive native call uses an isolated explicit
// root operand in this test closure; no OS trust store or production root option
// is added. The production factory must reject that same untrusted wire chain.
func TestDarwinOfflineNativeTrustSmoke(t *testing.T) {
	issuerHits := &atomic.Int32{}
	issuer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { issuerHits.Add(1); w.WriteHeader(http.StatusNotFound) }))
	defer issuer.Close()
	certs := nativeCertificateFixture(t, issuer.URL, nil)
	workspace := &tlsWorkspace{directory: t.TempDir()}
	rootPath := filepath.Join(t.TempDir(), "fixture-root.der")
	if err := os.WriteFile(rootPath, certs.root.Raw, 0600); err != nil {
		t.Fatal(err)
	}
	runner := func(ctx context.Context, args []string) ([]byte, error) {
		return runDarwinTrust(ctx, append(args, "-r", rootPath))
	}
	if err := verifyOfflineNativeChain(t.Context(), workspace, "approved.example", []*x509.Certificate{certs.leaf, certs.intermediate}, runner); err != nil {
		t.Fatal("native offline fixture trust failed", err)
	}
	server, hits := socketFixture(t)
	server.TLS.Certificates = []tls.Certificate{{Certificate: [][]byte{certs.leaf.Raw, certs.intermediate.Raw}, PrivateKey: certs.key}}
	book, route := approvedRoute(t, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
	connections := policy.NewConnectionBudget()
	transport := New(book, connections, policy.NewTrafficBudget(), func() bool { return true }, Options{StateDirectory: workspace.directory})
	transport.allowLocal = true
	if !transport.Supported() {
		t.Fatal("managed macOS adapter unavailable")
	}
	client, err := transport.Client(t.Context(), route)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	if client.tlsConfig.VerifyConnection == nil || !client.tlsConfig.InsecureSkipVerify {
		t.Fatal("mandatory offline verifier missing")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	conn, err := dialSocket(ctx, route.URL, client.HTTP())
	if conn != nil {
		_ = conn.CloseNow()
	}
	if err == nil || hits.Load() != 0 {
		t.Fatal("untrusted wire certificate reached WSS")
	}
	_ = client.Close()
	if connections.Snapshot().Total != 0 || issuerHits.Load() != 0 {
		t.Fatal("native trust leaked a connection or issuer request")
	}
	// Rebinding must use the actual attempt's cancellation, not its source lease.
	canceled, stop := context.WithCancel(t.Context())
	stop()
	if _, err := bindTLSContext(canceled, client.tlsConfig, transport.trust); err == nil {
		t.Fatal("canceled native attempt was bound")
	}
}
