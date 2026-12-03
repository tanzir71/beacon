//go:build darwin

package internet

import (
	"context"
	"crypto/tls"

	"github.com/tanzir71/beacon/internal/links/policy"
)

func platformTLSConfig(ctx context.Context, config *tls.Config, workspace *tlsWorkspace) (*tls.Config, error) {
	if workspace == nil || ctx.Err() != nil {
		return nil, ErrAdmission
	}
	// #nosec G402 -- The mandatory callback performs offline native trust, name,
	// expiry and server-auth validation, then Go signature/constraints checks.
	// The native SystemCertPool verifier can fetch issuers outside our dial guard.
	config.InsecureSkipVerify = true
	host := config.ServerName
	config.VerifyConnection = func(state tls.ConnectionState) error {
		return verifyOfflineNativeChain(ctx, workspace, host, state.PeerCertificates, runDarwinTrust)
	}
	return config, nil
}

func bindTLSContext(ctx context.Context, config *tls.Config, workspace *tlsWorkspace) (*tls.Config, error) {
	config = config.Clone()
	if !config.InsecureSkipVerify { // Explicit isolated test roots use Go's verifier.
		return config, nil
	}
	// crypto/tls does not interrupt arbitrary VerifyConnection callbacks. Bind
	// native process cancellation to this attempt, not just the long source lease.
	return platformTLSConfig(ctx, config, workspace)
}

func runDarwinTrust(ctx context.Context, args []string) ([]byte, error) {
	return runOfflineQuery(ctx, 2*policy.Internet().TLSCertificateBytes, "/usr/bin/security", args...)
}
