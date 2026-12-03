package internet

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"testing"
	"time"
)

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
