//go:build !darwin

package internet

import (
	"context"
	"crypto/tls"
)

func bindTLSContext(_ context.Context, config *tls.Config, _ *tlsWorkspace) (*tls.Config, error) {
	return config.Clone(), nil
}
