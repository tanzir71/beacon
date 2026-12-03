package internet

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"strings"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
)

// The only production runner is the fixed Darwin security utility. Keeping the
// bounded staging/chain checks platform neutral allows a small owner smoke on
// other hosts; those results never certify Apple's native trust decision.
func verifyOfflineNativeChain(ctx context.Context, workspace *tlsWorkspace, host string, peers []*x509.Certificate, run func(context.Context, []string) ([]byte, error)) (result error) {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if host == "" || strings.HasPrefix(host, "-") || strings.ContainsAny(host, "\x00\r\n\t ") || run == nil || boundedTLSCertificates(peers) != nil {
		return ErrAdmission
	}
	if err := peers[0].VerifyHostname(host); err != nil {
		return err
	}
	paths, cleanup, err := workspace.stage(peers)
	if err != nil {
		return err
	}
	defer func() { result = errors.Join(result, cleanup()) }()
	ctx, cancel := context.WithTimeout(ctx, time.Duration(policy.Internet().OperationMillis)*time.Millisecond)
	defer cancel()
	// No URL operand, alternative anchors/keychains, expiry override or interactive
	// trust mutation. -L disables issuer fetching, -R offline disables revocation
	// networking. -P exports the selected chain, even on failure: require exit 0.
	args := []string{"verify-cert", "-q", "-L", "-R", "offline", "-p", "ssl", "-n", host, "-P"}
	for _, path := range paths {
		args = append(args, "-c", path)
	}
	wire, err := run(ctx, args)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return verifySelectedNativeChain(host, peers[0], wire)
}

func verifySelectedNativeChain(host string, peer *x509.Certificate, wire []byte) error {
	limits := policy.Internet()
	if len(wire) > 2*limits.TLSCertificateBytes || peer == nil {
		return ErrAdmission
	}
	var chain []*x509.Certificate
	for {
		block, rest := pem.Decode(wire)
		if block == nil {
			break
		}
		if block.Type != "CERTIFICATE" || len(block.Headers) != 0 || len(chain) >= limits.TLSCertificates {
			return ErrAdmission
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return err
		}
		chain, wire = append(chain, cert), rest
	}
	if boundedTLSCertificates(chain) != nil || !bytes.Equal(chain[0].Raw, peer.Raw) {
		return ErrAdmission
	}
	// This is a second, offline cryptographic/constraints check, after native
	// trust success. Only the OS-selected anchor is trusted, never a system pool
	// with native network callbacks and never an arbitrary peer-provided root.
	roots, intermediates := x509.NewCertPool(), x509.NewCertPool()
	roots.AddCert(chain[len(chain)-1])
	for index := 1; index < len(chain)-1; index++ {
		intermediates.AddCert(chain[index])
	}
	_, err := chain[0].Verify(x509.VerifyOptions{Roots: roots, Intermediates: intermediates, DNSName: host, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}})
	return err
}
