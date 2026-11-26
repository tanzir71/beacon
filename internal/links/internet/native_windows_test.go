//go:build windows

package internet

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"errors"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/coder/websocket"
	"github.com/tanzir71/beacon/internal/links/policy"
)

// This engine trusts only an ephemeral memory store. It never installs a root
// in the user's or machine's stores, and each case has independent issuer cache.
func memoryChainEngine(t *testing.T, root []byte) windows.Handle {
	t.Helper()
	store, err := windows.CertOpenStore(windows.CERT_STORE_PROV_MEMORY, 0, 0, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = windows.CertCloseStore(store, 0) })
	cert, err := windows.CertCreateCertificateContext(windows.X509_ASN_ENCODING, &root[0], uint32(len(root))) // #nosec G115 -- generated bounded test certificate.
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = windows.CertFreeCertificateContext(cert) }()
	if err := windows.CertAddCertificateContextToStore(store, cert, windows.CERT_STORE_ADD_ALWAYS, nil); err != nil {
		t.Fatal(err)
	}
	type engineConfig struct {
		Size                                                         uint32
		RestrictedRoot, RestrictedTrust, RestrictedOther             windows.Handle
		AdditionalCount                                              uint32
		AdditionalStores                                             *windows.Handle
		Flags, RetrievalTimeout, MaxCachedCertificates, CycleModulus uint32
		ExclusiveRoot, ExclusiveTrustedPeople                        windows.Handle
		ExclusiveFlags                                               uint32
	}
	config := engineConfig{ExclusiveRoot: store, Flags: 4 | 0x2000}
	config.Size = uint32(unsafe.Sizeof(config))
	var engine windows.Handle
	proc := windows.NewLazySystemDLL("crypt32.dll").NewProc("CertCreateCertificateChainEngine")
	ok, _, err := proc.Call(uintptr(unsafe.Pointer(&config)), uintptr(unsafe.Pointer(&engine))) // #nosec G103 -- documented test-only engine ABI; both Go values remain live during this synchronous call.
	if ok == 0 {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _, _ = windows.NewLazySystemDLL("crypt32.dll").NewProc("CertFreeCertificateChainEngine").Call(uintptr(engine))
	})
	return engine
}

type nativeCertificates struct {
	root, intermediate, leaf *x509.Certificate
	key                      *ecdsa.PrivateKey
}

func nativeCertificateFixture(t *testing.T, issuerURL string, mutate func(*x509.Certificate)) nativeCertificates {
	t.Helper()
	now := time.Now()
	makeKey := func() *ecdsa.PrivateKey {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return key
	}
	issue := func(template, parent *x509.Certificate, key, signer *ecdsa.PrivateKey) *x509.Certificate {
		wire, err := x509.CreateCertificate(rand.Reader, template, parent, &key.PublicKey, signer)
		if err != nil {
			t.Fatal(err)
		}
		cert, err := x509.ParseCertificate(wire)
		if err != nil {
			t.Fatal(err)
		}
		return cert
	}
	rootKey, intermediateKey, leafKey := makeKey(), makeKey(), makeKey()
	rootTemplate := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Ephemeral fixture root"}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign}
	root := issue(rootTemplate, rootTemplate, rootKey, rootKey)
	intermediateTemplate := *rootTemplate
	intermediateTemplate.SerialNumber, intermediateTemplate.Subject.CommonName = big.NewInt(2), "Ephemeral issuer"
	intermediate := issue(&intermediateTemplate, root, intermediateKey, rootKey)
	leafTemplate := &x509.Certificate{SerialNumber: big.NewInt(3), Subject: pkix.Name{CommonName: "Ignored common name"}, DNSNames: []string{"approved.example"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, IssuingCertificateURL: []string{issuerURL + "/issuer"}, OCSPServer: []string{issuerURL + "/ocsp"}, CRLDistributionPoints: []string{issuerURL + "/crl"}}
	if mutate != nil {
		mutate(leafTemplate)
	}
	return nativeCertificates{root, intermediate, issue(leafTemplate, intermediate, leafKey, intermediateKey), leafKey}
}

func TestWindowsOfflineChainChecksTrustNameTimeUsageAndMissingIssuer(t *testing.T) {
	hits := &atomic.Int32{}
	issuer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits.Add(1); w.WriteHeader(http.StatusNotFound) }))
	defer issuer.Close()
	for _, mode := range []string{"valid", "wrong-name", "expired", "future", "client-only", "unknown-root", "missing-issuer", "tampered", "critical"} {
		t.Run(mode, func(t *testing.T) {
			certs := nativeCertificateFixture(t, issuer.URL, func(cert *x509.Certificate) {
				if mode == "expired" {
					cert.NotAfter = time.Now().Add(-time.Minute)
				}
				if mode == "future" {
					cert.NotBefore = time.Now().Add(5 * time.Minute)
				}
				if mode == "client-only" {
					cert.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
				}
				if mode == "critical" {
					cert.ExtraExtensions = []pkix.Extension{{Id: asn1.ObjectIdentifier{1, 2, 3, 4}, Critical: true, Value: []byte{5, 0}}}
				}
			})
			engine := memoryChainEngine(t, certs.root.Raw)
			if mode == "unknown-root" {
				other := nativeCertificateFixture(t, issuer.URL, nil)
				engine = memoryChainEngine(t, other.root.Raw)
			}
			chain := []*x509.Certificate{certs.leaf, certs.intermediate}
			if mode == "missing-issuer" {
				chain = chain[:1]
			}
			if mode == "tampered" {
				wire := append([]byte(nil), certs.leaf.Raw...)
				wire[len(wire)-1] ^= 1
				var err error
				chain[0], err = x509.ParseCertificate(wire)
				if err != nil {
					t.Fatal(err)
				}
			}
			host := "approved.example"
			if mode == "wrong-name" {
				host = "other.example"
			}
			err := verifyWindowsChain(host, chain, engine)
			if (err == nil) != (mode == "valid") {
				t.Fatal("native verifier result", mode, err)
			}
		})
	}
	if hits.Load() != 0 {
		t.Fatal("native verification fetched certificate URLs", hits.Load())
	}
}

func TestWindowsNativeTLSFactoryKeepsMandatoryOfflineVerification(t *testing.T) {
	config, err := verifiedTLSConfig("approved.example", nil)
	if err != nil || config == nil || config.VerifyConnection == nil || config.MinVersion != tls.VersionTLS13 {
		t.Fatal("native verified TLS configuration unavailable", err)
	}
	if err := config.VerifyConnection(tls.ConnectionState{}); err == nil {
		t.Fatal("native callback accepted no certificates")
	}
}

func TestWindowsConfiguredResolversAreLocalNumericState(t *testing.T) {
	servers, err := configuredResolvers()
	if err != nil && !errors.Is(err, ErrAdmission) {
		t.Fatal("native DNS configuration unavailable", err)
	}
	if err == nil && (len(servers) == 0 || len(servers) > policy.Internet().DNSServers) {
		t.Fatal("unbounded DNS configuration", servers)
	}
	t.Logf("Native configuration returned %d numeric DNS servers; no lookup issued", len(servers))
	for _, server := range servers {
		if !server.IsValid() || server.Port() != 53 {
			t.Fatal("non-numeric native DNS server", server)
		}
	}
	// Synthetic lists exercise filters without depending on the host adapter order.
	servers, err = windowsResolvers([]windowsDNSAdapter{{up: true, gateway: true, addresses: []netip.Addr{netip.MustParseAddr("192.0.2.53"), netip.MustParseAddr("192.0.2.53")}}, {up: false, gateway: true, addresses: []netip.Addr{netip.MustParseAddr("192.0.2.54")}}})
	if err != nil || len(servers) != 1 {
		t.Fatal("adapter filtering/deduplication failed", servers, err)
	}
}

func TestWindowsDNSFiltersPlaceholdersAndPreservesLinkLocalScope(t *testing.T) {
	for _, adapter := range []windowsDNSAdapter{{}, {up: true}, {gateway: true}} {
		adapter.addresses = []netip.Addr{netip.MustParseAddr("192.0.2.53")}
		if _, err := windowsResolvers([]windowsDNSAdapter{adapter}); err == nil {
			t.Fatal("down or gateway-free adapter supplied DNS")
		}
	}
	if _, err := windowsResolvers(nil); err == nil {
		t.Fatal("empty configuration gained a DNS fallback")
	}
	for _, address := range []string{"0.0.0.0", "224.0.0.1", "fec0::ffff:1", "ff02::1"} {
		if _, err := windowsResolvers([]windowsDNSAdapter{{up: true, gateway: true, addresses: []netip.Addr{netip.MustParseAddr(address)}}}); err == nil {
			t.Fatal("invalid native DNS target admitted", address)
		}
	}
	scoped := netip.MustParseAddr("fe80::53%12")
	servers, err := windowsResolvers([]windowsDNSAdapter{{up: true, gateway: true, addresses: []netip.Addr{scoped, netip.MustParseAddr("::ffff:192.0.2.53"), netip.MustParseAddr("192.0.2.53")}}})
	if err != nil || len(servers) != 2 || servers[0].Addr() != scoped {
		t.Fatal("DNS scope or alias canonicalization changed", servers, err)
	}
	if _, err := windowsResolvers(make([]windowsDNSAdapter, policy.Internet().DNSAdapters+1)); err == nil {
		t.Fatal("unbounded adapter list")
	}
}

func TestWindowsNativeVerifierCompletesGuardedWSSWithoutTrustWrites(t *testing.T) {
	server, hits := socketFixture(t)
	issuerHits := &atomic.Int32{}
	issuer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { issuerHits.Add(1); w.WriteHeader(http.StatusNotFound) }))
	defer issuer.Close()
	certs := nativeCertificateFixture(t, issuer.URL, nil)
	server.TLS.Certificates = []tls.Certificate{{Certificate: [][]byte{certs.leaf.Raw, certs.intermediate.Raw}, PrivateKey: certs.key}}
	book, route := approvedRoute(t, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
	connections := policy.NewConnectionBudget()
	transport := New(book, connections, policy.NewTrafficBudget(), func() bool { return true })
	transport.allowLocal = true
	client, err := transport.Client(t.Context(), route)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	if client.tlsConfig.VerifyConnection == nil {
		t.Fatal("native callback missing")
	}
	engine := memoryChainEngine(t, certs.root.Raw)
	client.tlsConfig.VerifyConnection = func(state tls.ConnectionState) error {
		return verifyWindowsChain(client.endpoint.Hostname(), state.PeerCertificates, engine)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	conn, err := dialSocket(ctx, route.URL, client.HTTP())
	if err != nil {
		t.Fatal("native offline verification failed on actual TLS", err)
	}
	defer func() { _ = conn.CloseNow() }()
	if err := conn.Write(ctx, websocket.MessageText, []byte("ciphertext fixture")); err != nil {
		t.Fatal(err)
	}
	_, data, err := conn.Read(ctx)
	if err != nil || string(data) != "ciphertext fixture" || hits.Load() != 1 {
		t.Fatal("native verified WSS did not round trip", err)
	}
	if counts := connections.Snapshot(); counts.Internet != 1 {
		t.Fatal("native path bypassed shared capacity", counts)
	}
	_ = client.Close()
	if connections.Snapshot().Total != 0 || issuerHits.Load() != 0 {
		t.Fatal("native socket not retired")
	}
}

func TestWindowsDefaultTLSFactoryRejectsAnUntrustedWireChain(t *testing.T) {
	server, hits := socketFixture(t)
	issuerHits := &atomic.Int32{}
	issuer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { issuerHits.Add(1); w.WriteHeader(http.StatusNotFound) }))
	defer issuer.Close()
	certs := nativeCertificateFixture(t, issuer.URL, nil)
	server.TLS.Certificates = []tls.Certificate{{Certificate: [][]byte{certs.leaf.Raw, certs.intermediate.Raw}, PrivateKey: certs.key}}
	book, route := approvedRoute(t, strings.Replace(server.URL, "https:", "wss:", 1)+"/inbox/")
	connections := policy.NewConnectionBudget()
	transport := New(book, connections, policy.NewTrafficBudget(), func() bool { return true })
	transport.allowLocal = true
	client, err := transport.Client(t.Context(), route)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if conn, err := dialSocket(ctx, route.URL, client.HTTP()); err == nil {
		_ = conn.CloseNow()
		t.Fatal("production native verifier trusted a temporary root")
	}
	_ = client.Close()
	if hits.Load() != 0 || issuerHits.Load() != 0 || connections.Snapshot().Total != 0 {
		t.Fatal("untrusted native TLS reached HTTP, fetched a certificate or leaked a socket")
	}
}
